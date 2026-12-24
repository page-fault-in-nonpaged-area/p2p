package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

type evidence struct {
	mutex   sync.Mutex
	content map[string]*bytes.Buffer
}

func (e *evidence) add(place string, parts ...[]byte) {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	if e.content[place] == nil {
		e.content[place] = &bytes.Buffer{}
	}
	for _, part := range parts {
		e.content[place].Write(part)
		e.content[place].WriteByte('\n')
	}
}

func (e *evidence) atGate(place string, gate *lab.Gate) {
	gate.Set(func(r lab.Request) lab.Act {
		e.add(place, r.Body, fmt.Append(nil, r.Object, r.Header))
		return lab.Act{}
	})
}

func TestNoSecretAnywhere(t *testing.T) {
	t.Parallel()
	l, w := newLab(t)
	e := &evidence{content: map[string]*bytes.Buffer{}}
	l.Watch = func(address string, call lab.Call, answer lab.Answer) {
		w.see(address, call, answer)
		body := answer.Body
		if call.Path == "/v1/apps" && answer.Status == http.StatusCreated {
			body = bytes.Replace(body, []byte(answer.Text("secret")), nil, 1)
		}
		e.add("answers", body, fmt.Append(nil, answer.Header))
	}
	secrets := map[string]string{"the signing key": l.SigningKey, "the first key to the storage": l.Storage.Secret}
	secrets["the first token for records"], _ = l.Receiver.NewToken()

	m := l.NewManager("manage", nil)
	secrets["the first password of the database"] = m.State.Password()
	m.Database.Watch(func(sent []byte) { e.add("requests to the database", sent) })
	e.atGate("requests to the storage", m.Storage)
	m.Init()
	m.Start()
	m.WaitHealth("healthy")
	secrets["the first master key"] = m.Master
	n := l.NewNode("node", nil)
	e.atGate("requests to the storage", n.Storage)
	n.Start()
	n.WaitHealth("healthy")
	secrets["the first admin secret"] = n.Admin
	alone := l.NewStandalone("alone", nil)
	alone.Start()
	secrets["the admin secret of the standalone node"] = alone.Admin

	owner, gone := m.NewApp("owner"), m.NewApp("gone")
	for _, app := range []lab.App{owner, gone} {
		secrets["the secret of "+app.Name], secrets["the app pass of "+app.Name] = app.Secret, app.Pass
		secrets["the data pass of "+app.Name], secrets["the publish pass of "+app.Name] = app.DataPass, app.PublishPass
	}
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.PublishPass, lock, "First.", admins, false)
	m.Fill(owner.DataPass, lock, 1, "roles", role("42", "admin"))
	m.Publish(owner.Secret, lock, "It fails with the fact.", returns(`{}[input.facts["organization"]]`), true)
	m.Switch(owner.Secret, lock, 1)
	m.Allow(owner.Secret, lock, gone, "use")
	n.WaitBundle(m.Newest())
	for _, app := range []lab.App{owner, gone} {
		if answer := n.Ask(app.Pass, ask(lock, 1, "42")); answer.Output() != "true" {
			t.Errorf("%s gets %s", app.Name, answer.Body)
		}
	}
	dump := l.Do(n.URL, lab.Call{Method: "GET", Path: "/v1/bundle", Credential: n.Admin})
	alone.Must("0003-200-01", lab.Call{Method: "PUT", Path: "/v1/bundle", Credential: alone.Admin, Body: dump.Body})
	if answer := alone.Ask(owner.Pass, ask(lock, 1, "42")); answer.Output() != "true" {
		t.Errorf("the standalone node gives %s", answer.Body)
	}

	m.Must("0003-200-01", lab.Call{Method: "DELETE", Path: "/v1/apps/" + gone.ID, Credential: gone.Secret})
	first := m.Master
	m.ReplaceMaster()
	secrets["the second master key"] = m.Master
	for master, state := range map[string]string{first: "0004-401-02", m.Master: "0004-200-01"} {
		if answer := m.Call(lab.Call{Method: "GET", Path: "/v1/apps", Credential: master}); answer.State != "p2pm-"+state {
			t.Errorf("beside the command master-key, a master key gets %d, wanted %s", answer.Status, state)
		}
	}
	replaceKeys(t, l, m, n, secrets)

	never := lab.App{ID: "app_never", Secret: "p2p_as_" + newBody()}
	l.Passes(&never)
	secrets["a secret that was never valid"], secrets["an app pass that was never valid"] = never.Secret, never.Pass
	for name, secret := range secrets {
		if strings.HasPrefix(secret, "p2p_") {
			misuse(t, l, m, n, e, owner, lock, name, secret)
			misuse(t, l, m, n, e, owner, lock, name, strings.ToUpper(secret))
			misuseCommands(l, m, e, secret)
		}
	}
	misuseFiles(t, l, m, n, e, secrets)
	m.WaitHealth("healthy")
	n.WaitHealth("healthy")
	for _, p := range []*lab.Program{m.Program, n.Program, alone.Program} {
		p.Stop()
	}
	e.add("database", m.State.Content())
	collect(l, e, m.Program, n.Program, alone.Program)
	lookForSecrets(t, l, e, secrets, owner)
}

func newBody() string {
	raw := make([]byte, sha256.Size)
	rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func replaceKeys(t *testing.T, l *lab.Lab, m *lab.Manager, n *lab.Node, secrets map[string]string) {
	t.Helper()
	secrets["the second admin secret"] = strings.TrimSpace(l.Tool("", "admin-secret"))
	l.Write("node-admin", secrets["the second admin secret"]+"\n")
	for state, admin := range map[string]string{"0002-401-02": n.Admin, "0002-200-01": secrets["the second admin secret"]} {
		if answer := l.Do(n.URL, lab.Call{Method: "GET", Path: "/v1/bundle", Credential: admin}); answer.State != "p2pd-"+state {
			t.Errorf("a dump gives %d, wanted %s", answer.Status, state)
		}
	}

	checkKey := strings.TrimSpace(l.Tool("", "signing-key", "--out", l.Folder+"/second-signing-key"))
	second, err := os.ReadFile(l.Folder + "/second-signing-key")
	if err != nil {
		t.Fatal(err)
	}
	secrets["the second signing key"] = strings.TrimSpace(string(second))
	restart := func(keys ...string) {
		for _, p := range []*lab.Program{n.Program, m.Program} {
			p.Configure(lab.Settings{"check_keys": keys})
			p.Restart()
			p.WaitHealth("healthy")
		}
	}
	restart(l.CheckKey, checkKey)
	before := m.Release()
	l.Write("signing-key", string(second))
	if !lab.Until(20*time.Second, func() bool { return m.Newest() != before }) {
		t.Error("p2p-m does not sign with the new key")
	}
	n.WaitBundle(m.Newest())
	restart(checkKey)

	secrets["the second token for records"], _ = l.Receiver.NewToken()
	l.Storage.NewKey()
	secrets["the second key to the storage"] = l.Storage.Secret
	m.NewApp("after the new key")
	if !lab.Until(30*time.Second, func() bool {
		return m.Call(lab.Call{Method: "POST", Path: lab.ReleaseBundle}).Status == http.StatusOK
	}) {
		t.Error("p2p-m does not use the new key to the storage")
	}
	secrets["the second password of the database"] = m.State.NewPassword()
	m.Database.Cut()
	m.WaitHealth("not_ready", "p2p-m cannot use its database.")
	m.Database.Open()
	m.WaitHealth("healthy")
	n.WaitBundle(m.Newest())
}

func misuse(t *testing.T, l *lab.Lab, m *lab.Manager, n *lab.Node, e *evidence, owner lab.App, lock, name, secret string) {
	t.Helper()
	escaped := strings.Replace(secret, "_", "%5F", 1)
	revision := m.Revision(owner.Secret, lock, 1, "roles")
	path, data := "/v1/locks/"+lock, "/v1/locks/"+lock+"/policy/1/data/"
	refused := []lab.Call{
		{Method: "POST", Path: "/v1/apps", Body: object{"name": "x", secret: 1}},
		{Method: "POST", Path: "/v1/apps", Body: object{"name": object{secret: 1}}},
		{Method: "POST", Path: "/v1/apps", Body: object{"name": "x", "metadata": object{secret: 1}}},
		{Method: "POST", Path: "/v1/apps", Body: object{"name": "x", "metadata": object{"x": object{secret: secret}}}},
		{Method: "POST", Path: "/v1/apps", Body: `{"name": "x", "p2p\u005f` + secret[4:] + `": 1}`},
		{Method: "POST", Path: "/v1/apps", Body: secret},
		{Method: "POST", Path: "/v1/apps", Body: `{"name": "x"}` + secret},
		{Method: "PATCH", Path: "/v1/apps/" + owner.ID, Query: url.Values{"key": {secret, secret}}, Body: object{"value": "x"}},
		{Method: "PATCH", Path: "/v1/apps/" + owner.ID, Query: url.Values{"key": {secret}}, Body: object{"value": object{secret: 1}}},
		{Method: "GET", Path: "/v1/apps/" + secret},
		{Method: "GET", Path: "/v1/apps/" + escaped},
		{Method: "GET", Path: "/v1/locks/" + secret},
		{Method: "GET", Path: "/v1/locks", Query: url.Values{secret: {"1"}}},
		{Method: "GET", Path: "/v1/locks", Query: url.Values{"copied_from": {secret}}},
		{Method: "GET", Path: "/v1/associations", Query: url.Values{"app": {secret}, "lock": {secret}, "pending": {secret}}},
		{Method: "GET", Path: "/v1/shared_policies", Query: url.Values{"app": {secret}}},
		{Method: "GET", Path: "/v1/shared_policies/" + secret},
		{Method: "GET", Path: path + "/policy/" + secret},
		{Method: "GET", Path: data + secret},
		{Method: "PUT", Path: path + "/associations/" + secret, Body: object{"access": "use"}},
		{Method: "PUT", Path: path + "/associations/" + owner.ID, Body: object{"access": secret}},
		{Method: "PUT", Path: path + "/version", Body: object{"version": secret}},
		{Method: "PATCH", Path: data + "roles", Body: lab.Change{Revision: secret, Put: []lab.Entry{role("1", "x")}}},
		{Method: "PATCH", Path: data + "roles", Body: lab.Change{Revision: revision, Put: []lab.Entry{{Key: []string{"acme", secret}, Value: 1}}}},
		{Method: "PATCH", Path: data + "roles", Body: lab.Change{Revision: revision, Put: []lab.Entry{{Key: []string{secret}, Value: []string{secret}}}}},
		{Method: "PATCH", Path: data + "roles", Body: lab.Change{Revision: revision, Put: []lab.Entry{{Key: []string{"acme", "1"}, Value: object{secret: secret}}}}},
		{Method: "POST", Path: path + "/policy", Body: lab.Form{"description": "x", "shared_policy": secret}},
		{Method: "POST", Path: path + "/policy", Body: lab.Form{"description": "x", "built_in": secret}},
		{Method: "POST", Path: path + "/policy", Body: form("x", everyone, secret, secret)},
		{Method: "POST", Path: path + "/policy", Body: form("x", returns(strings.ReplaceAll(secret, "-", "_")))},
		{Method: "POST", Path: path + "/policy", Body: form("x", returns(`"`+secret+`" + `))},
		{Method: "POST", Path: path + "/policy", Body: form("x", lab.Policy{File: "x = {}[\"" + secret + "\"]\n", Contract: noContract})},
		{Method: "POST", Path: path + "/policy", Body: form("x", lab.Policy{File: everyone.File, Contract: `{"` + secret + `": {"description": "x", "key": ["a"], "value": {"type": "` + secret + `"}}}`})},
		{Method: "POST", Path: path + "/policy", Header: http.Header{"Content-Type": {"multipart/form-data; " + secret + "=" + secret}}, Body: secret},
		{Method: "GET", Path: path, Header: http.Header{"Content-Type": {secret}, "X-" + secret: {secret}}},
	}
	for _, call := range refused {
		call.Credential = owner.Secret
		if answer := m.Call(call); answer.Status < 400 && call.Method != http.MethodGet {
			t.Errorf("%s in %s %s gives %d %s", name, call.Method, strings.ReplaceAll(call.Path, secret, "<the secret>"), answer.Status, answer.Body)
		}
	}
	for _, values := range [][]string{{secret}, {"Basic " + secret}, {"Bearer x" + secret}, {"Bearer " + secret, "Bearer " + secret}, {"Bearer " + secret + " x"}} {
		m.Call(lab.Call{Method: "GET", Path: "/v1/apps", Header: http.Header{"Authorization": values}})
		l.Do(n.URL, lab.Call{Method: "GET", Path: "/v1/bundle", Header: http.Header{"Authorization": values}})
		l.Do(n.URL, lab.Call{Method: "POST", Path: "/v1/decisions", Header: http.Header{"Authorization": values}, Body: ask(lock, 1, "42")})
	}
	m.Call(lab.Call{Method: "GET", Path: "/v1/apps", Credential: secret})
	l.Do(n.URL, lab.Call{Method: "GET", Path: "/v1/bundle", Credential: secret})
	l.Do(n.URL, lab.Call{Method: "PUT", Path: "/v1/bundle", Credential: secret, Body: object{secret: secret}})
	n.Ask(secret, ask(lock, 1, "42"))
	for _, question := range []any{
		lab.Question{Lock: lock, Version: 1, Caller: secret, Facts: map[string]any{"organization": secret, secret: secret}},
		lab.Question{Lock: lock, Version: 2, Caller: secret, Facts: map[string]any{"organization": secret}},
		lab.Question{Lock: lock, Version: "current", Caller: strings.Repeat(secret, 9), Facts: acme},
		lab.Question{Lock: secret, Version: 1, Caller: secret, Facts: acme},
		lab.Question{Lock: "lock_" + strings.ToLower(secret[bodyAt:bodyAt+4]), Version: secret, Caller: "42"},
		object{"lock": lock, "version": 1, "caller": "42", secret: secret}, secret,
	} {
		n.Ask(owner.Pass, lab.Question{})
		l.Do(n.URL, lab.Call{Method: "POST", Path: "/v1/decisions", Credential: owner.Pass, Body: question})
	}
	misuseGuard(t, l, n, e, owner, lock, secret)
	for _, address := range []string{m.URL, n.URL, m.Local, n.Local} {
		l.Do(address, lab.Call{Method: "GET", Path: "/" + secret, Query: url.Values{secret: {secret}}, Header: http.Header{secret: {secret}}})
		l.Do(address, lab.Call{Method: "POST", Path: "/v1/" + escaped, Body: secret})
	}
	for _, address := range []string{m.URL, n.URL} {
		for _, text := range []string{secret + "\r\n\r\n", "GET /" + secret + " HTTP/9.9\r\n\r\n", "GET / HTTP/1.1\r\nHost: x\r\n" + secret + "\r\n\r\n", "GET / HTTP/1.1\r\nHost: " + secret + "/\r\n\r\n"} {
			e.add("answers", sendRaw(t, l, address, text))
		}
	}
}

func misuseCommands(l *lab.Lab, m *lab.Manager, e *evidence, secret string) {
	command := func(ended lab.Ended) { e.add("output of commands", []byte(ended.Out), []byte(ended.Err)) }
	command(l.TryTool("", "pass", "app", "--secret-file", secret))
	command(l.TryTool("", secret))
	command(l.TryTool(secret+"x", "pass", "data"))
	command(m.Command("", "init", "--out", secret))
	command(m.Command(secret, "master-key"))
	l.Write("policy", "x = "+strings.ReplaceAll(secret, "-", "_")+"\n")
	l.Write("contract", `{"`+secret+`": 1}`)
	command(l.TryTool("", "check", "--policy", l.Folder+"/policy", "--contract", l.Folder+"/contract"))
	l.Write("contract", "{}")
	command(l.TryTool("", "check", "--policy", l.Folder+"/policy", "--contract", l.Folder+"/contract"))
}

func misuseGuard(t *testing.T, l *lab.Lab, n *lab.Node, e *evidence, owner lab.App, lock, secret string) {
	t.Helper()
	plain := guard.Facts{"organization": "acme"}
	for _, c := range []struct {
		lock, address, pass, caller string
		facts                       guard.Facts
		passFails                   error
	}{
		{lock, n.URL, secret, "42", plain, nil},
		{lock, n.URL, secret, "42", plain, errors.New(secret)},
		{lock, n.URL, owner.Pass, secret, guard.Facts{secret: secret, "organization": secret}, nil},
		{lock, n.URL, owner.Pass, "42", guard.Facts{secret: func() {}}, nil},
		{lock, n.URL, owner.Pass, "42", guard.Facts{secret: "\xff"}, nil},
		{lock, n.URL + "/" + secret, owner.Pass, "42", plain, nil},
		{"lock_" + strings.ToLower(secret[bodyAt:bodyAt+4]), n.URL, owner.Pass, secret, plain, nil},
		{secret, n.URL, owner.Pass, "42", plain, nil},
	} {
		g, err := guard.New(c.lock, guard.VersionNumber(1), guard.Options{
			Address: c.address, Roots: l.Authority.Roots, TimeLimit: patience,
			Pass: func(context.Context) (string, error) { return c.pass, c.passFails },
		})
		if err == nil {
			err = g.Run(t.Context(), c.caller, c.facts, func() {})
		}
		e.add("errors of the guard", fmt.Appendf(nil, "p2p guard: %v %+v %+v", err, err, g))
	}
}

func sendRaw(t *testing.T, l *lab.Lab, address, text string) []byte {
	t.Helper()
	connection, err := tls.Dial("tcp", strings.TrimPrefix(address, "https://"), &tls.Config{RootCAs: l.Authority.Roots})
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(patience))
	io.WriteString(connection, text)
	answer, _ := io.ReadAll(connection)
	return answer
}

func misuseFiles(t *testing.T, l *lab.Lab, m *lab.Manager, n *lab.Node, e *evidence, secrets map[string]string) {
	t.Helper()
	files := map[string][]byte{}
	password := filepath.Base(m.State.PasswordFile)
	for _, name := range []string{"signing-key", "node-admin", "storage.yml", "records-token", password} {
		content, err := os.ReadFile(l.Folder + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = content
	}
	for _, secret := range slices.Sorted(maps.Values(secrets)) {
		for name := range files {
			for _, wrong := range []string{secret + " x\n", "secret_access_key: [" + secret + "]\naccess_key_id: x\n", secret + ": " + secret + "\n"} {
				l.Write(name, wrong)
				m.CallLocal(lab.ReleaseBundle)
				m.CallLocal(lab.SendLog)
				n.CallLocal(lab.PullBundle)
				n.CallLocal(lab.SendRecords)
				l.Do(n.Local, lab.Call{Method: "GET", Path: "/health"})
				l.Do(m.Local, lab.Call{Method: "GET", Path: "/health"})
			}
		}
		l.Write(password, secret+"\n")
		m.Database.Cut()
		m.Database.Open()
		for _, operation := range []string{lab.ReleaseBundle, lab.SendLog, lab.CleanStorage} {
			m.CallLocal(operation)
		}
		refused := m.Command("yes\n", "master-key", "--out", l.Folder+"/no-master")
		e.add("output of commands", []byte(refused.Out), []byte(refused.Err))
		l.Do(m.Local, lab.Call{Method: "GET", Path: "/health"})
		l.Write(password, string(files[password]))
		for _, wrong := range []lab.Settings{
			{"admin_secret_file": secret}, {secret: secret}, {"records": "https://user:" + secret + "@example.com/"},
			{"check_keys": []string{secret}}, {"environment": secret}, {"poll_interval": secret},
		} {
			broken := n.SecondStart(wrong)
			e.add("refused starts", []byte(broken.Out), []byte(broken.Err))
		}
	}
	for name, content := range files {
		l.Write(name, string(content))
	}
}

func collect(l *lab.Lab, e *evidence, programs ...*lab.Program) {
	for _, p := range programs {
		e.add("log of "+p.Name, []byte(p.Log()))
		for path, content := range lab.Files(p.DataFolder()) {
			e.add("data folder of "+p.Name, []byte(path), content)
		}
		for path, content := range lab.Files(p.Folder) {
			if !strings.HasPrefix(path, p.DataFolder()) {
				e.add("output of "+p.Name, []byte(path), content)
			}
		}
		e.add("records of "+p.Name, l.Receiver.Text(p.Name))
	}
	for path, content := range lab.Files(l.Storage.Folder) {
		e.add("files of the storage", []byte(path), content)
	}
}

func lookForSecrets(t *testing.T, l *lab.Lab, e *evidence, secrets map[string]string, owner lab.App) {
	t.Helper()
	s := search{}
	for name, secret := range secrets {
		s.add(name, secret)
	}
	for name, content := range lab.Files(l.Folder) {
		if strings.HasSuffix(name, ".key") {
			s.addBytes("the private key of a certificate", privateNumber(t, content))
		}
	}
	for _, place := range slices.Sorted(maps.Keys(e.content)) {
		content := e.content[place].Bytes()
		t.Logf("%s: %d bytes", place, len(content))
		if found := s.in(content); len(found) > 0 {
			t.Errorf("%s: the search finds %q", place, found)
			t.Log(around(s, content))
		}
	}
	digest := sha256.Sum256([]byte(owner.Pass))
	for _, place := range []string{"files of the storage", "requests to the storage", "data folder of node", "database", "data folder of alone"} {
		if content := e.content[place]; content == nil || !bytes.Contains(content.Bytes(), []byte(hex.EncodeToString(digest[:]))) {
			t.Errorf("%s: not even the digest of an app pass is there, so this search proves nothing", place)
		}
	}
	for _, place := range []string{"log of node", "log of manage", "requests to the database", "records of node", "records of manage", "answers", "refused starts", "output of commands", "errors of the guard"} {
		if content := e.content[place]; content == nil || !bytes.Contains(content.Bytes(), []byte("p2p")) && !bytes.Contains(content.Bytes(), []byte(owner.ID)) {
			t.Errorf("%s: there is nothing to search", place)
		}
	}
	for _, place := range []string{"answers", "records of node"} {
		if !bytes.Contains(e.content[place].Bytes(), []byte("p2p_[hidden]")) {
			t.Errorf("%s: no secret had to be hidden, so this search proves nothing", place)
		}
	}
}

func around(s search, content []byte) string {
	const more = 150
	for i := range content {
		if part := content[i:min(len(content), i+3*textWindow)]; len(s.in(part)) > 0 {
			return fmt.Sprintf("%q", content[max(0, i-more):min(len(content), i+more)])
		}
	}
	return ""
}
