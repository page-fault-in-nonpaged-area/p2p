package faults

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const opaSettings = `services:
  storage:
    url: %s/%s
    tls: {ca_cert: %s}
    credentials: {s3_signing: {environment_credentials: {}}}
  receiver:
    url: %s
    tls: {ca_cert: %s}
    credentials: {bearer: {token: %q}}
keys:
  faults:
    algorithm: ES256
    key: %q
persistence_directory: %s
decision_logs:
  service: receiver
  resource: /opa
  reporting: {%s}
bundles:
`

const opaBundle = `  %s:
    service: storage
    resource: opa/%s.tar.gz
    persist: true
    signing: {keyid: faults}
    polling: {min_delay_seconds: %d, max_delay_seconds: %d}
`

var opaBundles = []string{"proof", "others", "roles", "policy", "mark"}

type object = map[string]any

type opaSystem struct {
	t        testing.TB
	lab      *lab.Lab
	storage  *lab.Gate
	server   *lab.Program
	app      lab.App
	history  *history
	people   int
	data     string
	mutex    sync.Mutex
	key      string
	stranger string
	built    map[string][]byte
	put      map[string]string
}

func newOPASystem(t testing.TB, l *lab.Lab, h *history, people, poll int, data string) *opaSystem {
	t.Helper()
	o := &opaSystem{t: t, lab: l, storage: l.Storage.NewGate("opa"), app: l.NewAppAlone("app_main"), history: h, people: people,
		data: data, built: map[string][]byte{}, put: map[string]string{}}
	var public string
	o.key, public = o.newKey("opa-signing.key")
	o.stranger, _ = o.newKey("opa-stranger.key")
	token, _ := l.Receiver.NewToken()
	o.server = l.NewProgram("opa", *opaPath, func(p *lab.Program, pair lab.Pair) ([]string, []string) {
		if o.data == "" {
			o.data = p.DataFolder()
			if err := os.MkdirAll(o.data, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		text := fmt.Sprintf(opaSettings, o.storage.URL, lab.Bundles, l.Authority.File, l.Receiver.Gate.URL, l.Authority.File, token, public, o.data, *opaReporting)
		for _, name := range opaBundles {
			text += fmt.Sprintf(opaBundle, name, name, poll, poll)
		}
		return []string{"run", "--server", "--addr", p.PublicAddress(), "--diagnostic-addr", p.Local, "--config-file", l.Write("opa.yml", text),
				"--tls-cert-file", pair.Certificate, "--tls-private-key-file", pair.Key,
				"--log-level", "error", "--skip-version-check", "--shutdown-grace-period", "60"},
			o.environment()
	})
	return o
}

func (o *opaSystem) environment() []string {
	return []string{"AWS_ACCESS_KEY_ID=lab", "AWS_SECRET_ACCESS_KEY=" + o.lab.Storage.Secret, "AWS_REGION=us-east-1"}
}

func (o *opaSystem) newKey(name string) (file, public string) {
	o.t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	o.must(err)
	private, err := x509.MarshalPKCS8PrivateKey(key)
	o.must(err)
	raw, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	o.must(err)
	file = o.lab.Write(name, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})))
	return file, string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: raw}))
}

func (o *opaSystem) must(err error) {
	if err != nil {
		o.t.Helper()
		o.t.Fatal(err)
	}
}

func (o *opaSystem) program() *lab.Program { return o.server }

func (o *opaSystem) gate() *lab.Gate { return o.storage }

func (o *opaSystem) isLook(r lab.Request) bool { return r.Object == opaObject("roles") }

func opaObject(bundle string) string { return "opa/" + bundle + ".tar.gz" }

func asJSON(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
}

func (o *opaSystem) pack(name string, key string, roots []string, files map[string][]byte) []byte {
	o.t.Helper()
	folder, err := os.MkdirTemp(o.lab.Folder, "opa-source-")
	o.must(err)
	defer os.RemoveAll(folder)
	files[".manifest"] = asJSON(object{"revision": name, "roots": roots})
	for file, content := range files {
		o.must(os.MkdirAll(filepath.Dir(filepath.Join(folder, file)), 0o700))
		o.must(os.WriteFile(filepath.Join(folder, file), content, 0o600))
	}
	out, err := exec.Command(*opaPath, "sign", "--signing-alg", "ES256", "--signing-key", key, "--bundle", "--output-file-path", folder, folder).CombinedOutput()
	if err != nil {
		o.t.Fatalf("opa sign: %v\n%s", err, out)
	}
	files[".signatures.json"], err = os.ReadFile(filepath.Join(folder, ".signatures.json"))
	o.must(err)
	var archive bytes.Buffer
	zipped := gzip.NewWriter(&archive)
	writer := tar.NewWriter(zipped)
	names := []string{".signatures.json"}
	for file := range files {
		if file != names[0] {
			names = append(names, file)
		}
	}
	slices.Sort(names[1:])
	for _, file := range names {
		o.must(writer.WriteHeader(&tar.Header{Name: "/" + file, Mode: 0o600, Size: int64(len(files[file]))}))
		_, err := writer.Write(files[file])
		o.must(err)
	}
	o.must(writer.Close())
	o.must(zipped.Close())
	return archive.Bytes()
}

func (o *opaSystem) sources(name string, g generation) (key string, roots []string, files func() map[string][]byte) {
	data := func(value any) func() map[string][]byte {
		return func() map[string][]byte { return map[string][]byte{"data.json": asJSON(value)} }
	}
	locks := []string{mainLock, secondLock, slowLock, meanLock}
	switch name {
	case "proof":
		digest := sha256.Sum256([]byte(o.app.Pass))
		associations := object{}
		for _, lock := range locks {
			associations[lock] = object{o.app.ID: true}
		}
		return "always", []string{"apps", "associations"}, data(object{"apps": object{o.app.ID: hex.EncodeToString(digest[:])}, "associations": associations})
	case "others":
		return "always", []string{"locks/lock_slow", "locks/lock_mean", "system"}, func() map[string][]byte {
			return map[string][]byte{"slow.rego": fmt.Appendf(nil, slowRego, slowTurnsOfOPA), "mean.rego": []byte(meanRego), "mask.rego": []byte(maskRego)}
		}
	case "roles":
		return fmt.Sprint(g.roles), []string{"roles"}, func() map[string][]byte {
			roles := object{last: object{last: object{"role": last, "number": g.roles}}}
			for person := range o.people {
				in, there := roles[project(person)].(object)
				if !there {
					in = object{}
					roles[project(person)] = in
				}
				in[user(person)] = object{"role": roleOf(person, g.roles), "number": g.roles}
			}
			return map[string][]byte{"data.json": asJSON(object{"roles": roles})}
		}
	case "policy":
		return fmt.Sprint(g.policy), []string{"locks/lock_main", "locks/lock_second"}, func() map[string][]byte {
			return map[string][]byte{"main.rego": fmt.Appendf(nil, mainRego, mainLock, g.policy, mainLock), "second.rego": fmt.Appendf(nil, mainRego, secondLock, g.policy, secondLock)}
		}
	}
	return fmt.Sprint(g.number), []string{"mark"}, data(object{"mark": object{"number": g.number}})
}

func (o *opaSystem) build(name string, g generation) (kept string, content []byte) {
	o.t.Helper()
	key, roots, files := o.sources(name, g)
	kept = name + "-" + key
	o.mutex.Lock()
	content = o.built[kept]
	o.mutex.Unlock()
	if content != nil {
		return kept, content
	}
	content = o.pack(kept, o.key, roots, files())
	o.mutex.Lock()
	defer o.mutex.Unlock()
	o.built[kept] = content
	return kept, content
}

func (o *opaSystem) prepare(g generation) func() {
	o.t.Helper()
	for _, name := range opaBundles {
		o.build(name, g)
	}
	return func() {
		o.t.Helper()
		o.history.add(g)
		o.putBack(g)
	}
}

func (o *opaSystem) putBack(g generation) {
	o.t.Helper()
	for _, name := range opaBundles {
		if kept, content := o.build(name, g); o.put[name] != kept {
			o.lab.Storage.Put(lab.Bundles, opaObject(name), content)
			o.put[name] = kept
		}
	}
}

func (o *opaSystem) publishWithoutSecondPolicy(g generation) {
	o.t.Helper()
	o.putArchive("policy", o.pack("broken", o.key, []string{"locks/lock_main", "locks/lock_second"}, map[string][]byte{"main.rego": []byte("package locks.lock_main\n\nanswer := {\n")}))
	o.history.add(generation{number: g.number, roles: g.roles})
	kept, content := o.build("mark", g)
	o.putArchive("mark", content)
	o.put["mark"] = kept
}

func (o *opaSystem) putArchive(name string, content []byte) {
	o.t.Helper()
	o.lab.Storage.Put(lab.Bundles, opaObject(name), content)
	o.put[name] = ""
}

func (o *opaSystem) harms(unused generation) []harm {
	o.t.Helper()
	_, roots, files := o.sources("policy", unused)
	good, stranger := o.pack("unused", o.key, roots, files()), o.pack("unused", o.stranger, roots, files())
	put := func(content []byte) func() { return func() { o.putArchive("policy", content) } }
	at := opaObject("policy")
	return []harm{
		{"half a bundle", at, "", put(good[:len(good)/2])},
		{"one wrong bit in the bundle", at, "", put(changedAt(good, 0.5))},
		{"the signature of a stranger", at, "", put(stranger)},
	}
}

func (o *opaSystem) savedFile(name string) string {
	return filepath.Join(o.data, "bundles", name, "bundle.tar.gz")
}

func (o *opaSystem) savedAll() bool {
	for name, kept := range o.put {
		saved, err := os.ReadFile(o.savedFile(name))
		if err != nil || !bytes.Equal(saved, o.built[kept]) {
			return false
		}
	}
	return true
}

func (o *opaSystem) damageSaved() (damaged string) {
	o.t.Helper()
	damageFile(o.t, o.savedFile("roles"))
	return opaObject("roles")
}

func (o *opaSystem) wire(q question) []byte {
	return written("/v1/data/locks/"+q.lock+"/answer", "", "", asJSON(object{"input": object{
		"app": o.app.ID, "pass": o.app.Pass, "caller": q.caller, "project": project(q.person),
	}}))
}

func (o *opaSystem) judge(q question, status int, body []byte) reply {
	var answer struct {
		ID     string          `json:"decision_id"`
		Result json.RawMessage `json:"result"`
	}
	if status != 200 || json.Unmarshal(body, &answer) != nil {
		return reply{id: answer.ID, class: strange}
	}
	r := reply{id: answer.ID, class: empty}
	if len(answer.Result) == 0 {
		return r
	}
	if q.lock == meanLock {
		r.class = limited
		return r
	}
	r.versions, r.class = o.history.judge(q, answer.Result, 0)
	return r
}

func (o *opaSystem) hostile() []attack {
	question := func(fact string) []byte {
		return fmt.Appendf(nil, `{"input":{"app":%q,"pass":%q,"caller":"x","project":%s}}`, o.app.ID, o.app.Pass, strings.TrimSpace(fact))
	}
	return hostileQuestions(question, func(body []byte, encoding string) []byte {
		return written("/v1/data/locks/"+mainLock+"/answer", "", encoding, body)
	})
}
