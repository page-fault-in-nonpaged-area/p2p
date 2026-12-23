package faults

import (
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/contract"
	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/credential"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	installation  = "installation_faults"
	series        = 1
	keptSets      = 8
	uploadsAtOnce = 8
	brokenPolicy  = "def evaluate(input data):\n    return True\n"
)

type nodeSystem struct {
	t        testing.TB
	lab      *lab.Lab
	node     *lab.Node
	app      lab.App
	history  *history
	people   int
	mutex    sync.Mutex
	uploaded map[bundle.Digest]bool
	roots    map[int64][]byte
	sets     map[int64]dataSet
	forms    []partForm
}

func newNodeSystem(t testing.TB, l *lab.Lab, h *history, people int, settings lab.Settings) *nodeSystem {
	t.Helper()
	return &nodeSystem{
		t: t, lab: l, node: l.NewNode("node", settings), app: l.NewAppAlone("app_main"), history: h, people: people,
		uploaded: map[bundle.Digest]bool{}, roots: map[int64][]byte{}, sets: map[int64]dataSet{},
	}
}

func (n *nodeSystem) program() *lab.Program { return n.node.Program }

func (n *nodeSystem) gate() *lab.Gate { return n.node.Storage }

func (n *nodeSystem) isLook(r lab.Request) bool { return r.Root() }

type roleValue struct {
	Role   string `json:"role"`
	Number int64  `json:"number"`
}

func roleEntries(people int, roles int64) []lab.Entry {
	entries := []lab.Entry{{Key: []string{last, last}, Value: roleValue{last, roles}}}
	for person := range people {
		entries = append(entries, lab.Entry{Key: []string{project(person), user(person)}, Value: roleValue{roleOf(person, roles), roles}})
	}
	return entries
}

func (n *nodeSystem) document(g generation, second string) bundle.Document {
	data := map[string][]lab.Entry{"mark": {{Key: []string{"number"}, Value: g.number}}, "roles": nil}
	version := func(file, contract string, data map[string][]lab.Entry) []lab.Version {
		return []lab.Version{{Number: 1, Policy: lab.Policy{File: file, Contract: contract}, Data: data}}
	}
	apps := []lab.App{n.app}
	return lab.Document(
		lab.Lock{ID: mainLock, Apps: apps, Versions: version(policyOf(g.policy), mainContract, data)},
		lab.Lock{ID: secondLock, Apps: apps, Versions: version(second, mainContract, data)},
		lab.Lock{ID: slowLock, Apps: apps, Versions: version(fmt.Sprintf(slowPolicy, slowTurns), mainContract, data)},
		lab.Lock{ID: meanLock, Apps: apps, Versions: version(meanPolicy, noContract, nil)},
	)
}

func (n *nodeSystem) convert(document bundle.Document, number int64) (bundle.Root, map[bundle.Digest][]byte) {
	n.t.Helper()
	root, files, problems := bundle.FromDocument(document, bundle.Number{Series: series, Count: number}, time.Now())
	if len(problems) > 0 {
		n.t.Fatal(problems)
	}
	root.Installation = installation
	return root, files
}

func (n *nodeSystem) lockIn(root bundle.Root, files map[bundle.Digest][]byte, lock string) (bundle.Shard, *bundle.Lock) {
	n.t.Helper()
	number := bundle.ShardOf(lock)
	shard, err := bundle.ReadShard(files[root.Shards[number].SHA256], number)
	if err != nil {
		n.t.Fatal(err)
	}
	at := slices.IndexFunc(shard.Locks, func(l bundle.Lock) bool { return l.Lock == lock })
	return shard, &shard.Locks[at]
}

type dataSet struct {
	parts []bundle.Part
	files map[bundle.Digest][]byte
}

type partForm struct {
	first contract.Key
	lines []lineForm
}

type lineForm struct {
	person int
	key    string
}

func (n *nodeSystem) builtByP2P(roles int64) dataSet {
	n.t.Helper()
	only := lab.Version{Number: 1, Policy: lab.Policy{File: policyOf(1), Contract: mainContract}, Data: map[string][]lab.Entry{"roles": roleEntries(n.people, roles)}}
	root, files := n.convert(lab.Document(lab.Lock{ID: mainLock, Apps: []lab.App{n.app}, Versions: []lab.Version{only}}), roles)
	_, lock := n.lockIn(root, files, mainLock)
	made := dataSet{lock.Versions[0].Data["roles"], map[bundle.Digest][]byte{}}
	for _, part := range made.parts {
		made.files[part.SHA256] = files[part.SHA256]
	}
	return made
}

func (n *nodeSystem) formOfParts() []partForm {
	n.t.Helper()
	const nobody = -1
	persons := map[string]int{fmt.Sprintf("[%q,%q]", last, last): nobody}
	for person := range n.people {
		persons[fmt.Sprintf("[%q,%q]", project(person), user(person))] = person
	}
	keys := slices.Sorted(maps.Keys(persons))
	var forms []partForm
	for _, part := range n.builtByP2P(1).parts {
		form := partForm{first: part.First}
		for _, key := range keys[:part.Entries] {
			form.lines = append(form.lines, lineForm{persons[key], key})
		}
		keys = keys[part.Entries:]
		forms = append(forms, form)
	}
	return forms
}

func (f partForm) write(roles int64) []byte {
	file := []byte(`{"entries":[`)
	for i, line := range f.lines {
		if i > 0 {
			file = append(file, ',')
		}
		role := last
		if line.person >= 0 {
			role = roleOf(line.person, roles)
		}
		file = append(append(append(file, '['), line.key...), `,{"number":`...)
		file = append(append(append(strconv.AppendInt(file, roles, 10), `,"role":"`...), role...), `"}]`...)
	}
	return append(file, "]}"...)
}

func (n *nodeSystem) rolesOf(roles int64) dataSet {
	n.t.Helper()
	n.mutex.Lock()
	defer n.mutex.Unlock()
	if made, there := n.sets[roles]; there {
		return made
	}
	if n.forms == nil {
		n.forms = n.formOfParts()
	}
	made := dataSet{files: map[bundle.Digest][]byte{}}
	for _, form := range n.forms {
		file := form.write(roles)
		reference := bundle.ReferenceTo(file)
		made.parts = append(made.parts, bundle.Part{First: form.first, Entries: len(form.lines), SHA256: reference.SHA256, Size: reference.Size})
		made.files[reference.SHA256] = file
	}
	n.sets[roles] = made
	if len(n.sets) > keptSets {
		delete(n.sets, slices.Min(slices.Collect(maps.Keys(n.sets))))
	}
	return made
}

func (n *nodeSystem) build(g generation, second string) (bundle.Root, map[bundle.Digest][]byte) {
	n.t.Helper()
	roles := n.rolesOf(g.roles)
	root, files := n.convert(n.document(g, second), g.number)
	for _, name := range []string{mainLock, secondLock, slowLock} {
		shard, lock := n.lockIn(root, files, name)
		lock.Versions[0].Data["roles"] = roles.parts
		file := bundle.WriteShard(shard)
		reference := bundle.ReferenceTo(file)
		root.Shards[bundle.ShardOf(name)], files[reference.SHA256] = reference, file
	}
	maps.Copy(files, roles.files)
	return root, files
}

func (n *nodeSystem) seal(root bundle.Root, signingKey string) []byte {
	n.t.Helper()
	key, valid := credential.ParseSigningKey(signingKey)
	if !valid {
		n.t.Fatal("the signing key has a wrong form")
	}
	return bundle.SealBundle(root, key)
}

func objectOf(digest bundle.Digest) string { return lab.Environment + "/" + digest.Path() }

func (n *nodeSystem) upload(files map[bundle.Digest][]byte) {
	n.t.Helper()
	var group sync.WaitGroup
	places := make(chan struct{}, uploadsAtOnce)
	for digest, file := range files {
		if !n.uploaded[digest] {
			n.uploaded[digest] = true
			places <- struct{}{}
			group.Go(func() {
				n.lab.Storage.Put(lab.Bundles, objectOf(digest), file)
				<-places
			})
		}
	}
	group.Wait()
}

func (n *nodeSystem) ready(g generation, second string) func() {
	n.t.Helper()
	root, files := n.build(g, second)
	sealed := n.seal(root, n.lab.SigningKey)
	n.mutex.Lock()
	defer n.mutex.Unlock()
	n.roots[g.number] = sealed
	return func() {
		n.t.Helper()
		n.upload(files)
		n.history.add(g)
		n.lab.Storage.PutRoot(lab.Bundles, sealed)
	}
}

func (n *nodeSystem) prepare(g generation) func() {
	n.t.Helper()
	return n.ready(g, policyOf(g.policy))
}

func (n *nodeSystem) publishWithoutSecondPolicy(g generation) {
	n.t.Helper()
	g.secondBroken = true
	n.ready(g, brokenPolicy)()
}

func (n *nodeSystem) putBack(g generation) {
	n.t.Helper()
	n.lab.Storage.PutRoot(lab.Bundles, n.roots[g.number])
}

func changedAt(content []byte, share float64) []byte {
	changed := bytes.Clone(content)
	at := int(float64(len(changed)) * share)
	if changed[at]++; content[at] != 'A' {
		changed[at] = 'A'
	}
	return changed
}

func (n *nodeSystem) harms(unused generation) []harm {
	n.t.Helper()
	root, files := n.build(unused, policyOf(unused.policy))
	good := n.seal(root, n.lab.SigningKey)
	n.lab.Tool("", "signing-key", "--out", filepath.Join(n.lab.Folder, "stranger-key"))
	strangerKey, err := os.ReadFile(filepath.Join(n.lab.Folder, "stranger-key"))
	if err != nil {
		n.t.Fatal(err)
	}
	put := func(content []byte) func() { return func() { n.lab.Storage.PutRoot(lab.Bundles, content) } }
	const newestRoot = lab.Environment + "/root"
	list := []harm{
		{"half a root", newestRoot, unknownForm, put(good[:len(good)/2])},
		{"one wrong bit in the root", newestRoot, wrongSignature, put(changedAt(good, 0.5))},
		{"the signature of a stranger", newestRoot, wrongSignature, put(n.seal(root, strings.TrimSpace(string(strangerKey))))},
	}
	own := root.Shards[bundle.ShardOf(mainLock)].SHA256
	damaged := map[string][]byte{"one wrong bit in a file": changedAt(files[own], 0.5), "half a file": files[own][:len(files[own])/2]}
	for _, name := range []string{"one wrong bit in a file", "half a file"} {
		list = append(list, harm{name, objectOf(own), partIsWrong, func() {
			delete(files, own)
			n.upload(files)
			n.lab.Storage.Put(lab.Bundles, objectOf(own), damaged[name])
			put(good)()
		}})
	}
	return append(list, harm{"a missing file", objectOf(own), partIsWrong, func() {
		n.lab.Storage.Delete(lab.Bundles, objectOf(own))
		put(good)()
	}})
}

func (n *nodeSystem) savedFile(name string) string {
	return filepath.Join(n.node.DataFolder(), "bundle", name)
}

func (n *nodeSystem) saved() (number int64, err error) {
	content, err := os.ReadFile(n.savedFile("root"))
	if err != nil {
		return 0, err
	}
	key, _ := credential.ParseSigningKey(n.lab.SigningKey)
	root, _, err := bundle.OpenBundle(content, []ed25519.PublicKey{key.Public().(ed25519.PublicKey)})
	if err != nil {
		return 0, err
	}
	names, err := bundle.Names(content, func(reference bundle.Reference) ([]byte, error) { return n.savedPart(reference.SHA256) })
	for digest := range names {
		_, wrong := n.savedPart(digest)
		err = errors.Join(err, wrong)
	}
	return root.Number.Count, err
}

func (n *nodeSystem) savedPart(digest bundle.Digest) ([]byte, error) {
	content, err := os.ReadFile(n.savedFile(digest.Path()))
	if err == nil && bundle.ReferenceTo(content).SHA256 != digest {
		err = fmt.Errorf("the saved file %s is damaged", digest.Path())
	}
	return content, err
}

func (n *nodeSystem) savedAll() bool {
	n.history.mutex.RLock()
	newest := n.history.newest.number
	n.history.mutex.RUnlock()
	number, err := n.saved()
	return err == nil && number == newest
}

func (n *nodeSystem) damageSaved() (damaged string) {
	n.t.Helper()
	largest, size := "", int64(0)
	filepath.WalkDir(n.savedFile("parts"), func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil && info.Size() > size {
				largest, size = path, info.Size()
			}
		}
		return nil
	})
	damageFile(n.t, largest)
	return lab.Environment + strings.TrimPrefix(largest, n.savedFile(""))
}

func damageFile(t testing.TB, path string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, changedAt(content, 0.5), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (n *nodeSystem) wire(q question) []byte {
	facts := map[string]any{"project": project(q.person)}
	if q.turns > 0 {
		facts["turns"] = q.turns
	}
	body, _ := json.Marshal(lab.Question{Lock: q.lock, Version: 1, Caller: q.caller, Facts: facts})
	return written("/v1/decisions", n.app.Pass, "", body)
}

var classOfState = map[string]class{
	"0001-422-08": refused, "0001-422-0a": limited, "0001-429-0b": busy, "0001-503-0c": unready,
}

func (n *nodeSystem) judge(q question, status int, body []byte) reply {
	var answer struct {
		Output     json.RawMessage `json:"output"`
		Lock       string          `json:"lock"`
		Version    int             `json:"version"`
		Bundle     string          `json:"bundle"`
		DecisionID string          `json:"decision_id"`
		State      string          `json:"state"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.DecisionID == "" {
		return reply{class: strange}
	}
	r := reply{id: answer.DecisionID, class: strange}
	state := strings.TrimPrefix(answer.State, lab.Environment+"/p-p2pd-")
	if known, there := classOfState[state]; there && state[5:8] == fmt.Sprint(status) && (known != refused || q.lock == secondLock) {
		r.class = known
	}
	if status != 200 || state != "0001-200-01" {
		return r
	}
	number, valid := bundle.ParseNumber(answer.Bundle)
	if q.lock == meanLock || !valid || number.Series != series || number.Count == 0 || answer.Lock != q.lock || answer.Version != 1 {
		r.class = wrong
		return r
	}
	r.versions, r.class = n.history.judge(q, answer.Output, number.Count)
	return r
}

func (n *nodeSystem) hostile() []attack {
	question := func(facts string) []byte {
		return fmt.Appendf(nil, `{"lock":%q,"version":1,"caller":"x","facts":{"project":%s}}`, mainLock, facts)
	}
	return hostileQuestions(question, func(body []byte, encoding string) []byte {
		return written("/v1/decisions", n.app.Pass, encoding, body)
	})
}

func hostileQuestions(question func(fact string) []byte, wire func(body []byte, encoding string) []byte) []attack {
	const (
		tooLarge    = 1 << 20
		tooDeep     = 20000
		unpacked    = 64 << 20
		alittleDeep = 40
	)
	nested := func(depth int) string { return strings.Repeat("[", depth) + strings.Repeat("]", depth) }
	return []attack{
		{"nothing wrong", http.StatusOK, wire(question(`"project-000"`), "")},
		{"large", http.StatusBadRequest, wire(question(`"`+strings.Repeat("a", tooLarge)+`"`), "")},
		{"deep", http.StatusBadRequest, wire(question(nested(tooDeep)), "")},
		{"a little deep", http.StatusBadRequest, wire(question(nested(alittleDeep)), "")},
		{"open brackets", http.StatusBadRequest, wire([]byte(strings.Repeat(`{"a":[`, tooDeep/2)), "")},
		{"compressed", http.StatusBadRequest, wire(packed(question(`"`+strings.Repeat("a", unpacked)+`"`)), "gzip")},
	}
}

func packed(content []byte) []byte {
	var out bytes.Buffer
	writer := gzip.NewWriter(&out)
	writer.Write(content)
	writer.Close()
	return out.Bytes()
}
