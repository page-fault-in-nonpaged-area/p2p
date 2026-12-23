package lab

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type App struct {
	ID, Name, Secret            string
	Pass, DataPass, PublishPass string
}

type Entry struct {
	Key   []string `json:"key"`
	Value any      `json:"value"`
}

type Change struct {
	Revision    string     `json:"revision"`
	Put         []Entry    `json:"put,omitempty"`
	Remove      [][]string `json:"remove,omitempty"`
	ReplaceAll  bool       `json:"replace_all,omitempty"`
	AllVersions bool       `json:"all_versions,omitempty"`
}

type Policy struct {
	File, Contract string
}

func (m *Manager) Call(call Call) Answer {
	m.lab.t.Helper()
	return m.lab.Do(m.URL, call)
}

func (m *Manager) Must(state string, call Call) Answer {
	m.lab.t.Helper()
	answer := m.Call(call)
	if answer.State != "p2pm-"+state {
		m.lab.t.Fatalf("%s %s gives %d %s, wanted %s", call.Method, call.Path, answer.Status, answer.Body, state)
	}
	return answer
}

func (l *Lab) Passes(app *App) {
	l.t.Helper()
	l.owners.Store(app.Secret, app.ID)
	for kind, pass := range map[string]*string{"app": &app.Pass, "data": &app.DataPass, "publish": &app.PublishPass} {
		*pass = strings.TrimSuffix(l.Tool(app.Secret, "pass", kind), "\n")
		l.owners.Store(*pass, app.ID)
	}
}

func (m *Manager) NewApp(name string) App {
	m.lab.t.Helper()
	answer := m.Must("0001-201-01", Call{Method: http.MethodPost, Path: "/v1/apps", Body: Settings{"name": name}})
	app := App{ID: answer.Text("app"), Name: name, Secret: answer.Text("secret")}
	m.lab.Passes(&app)
	return app
}

func (m *Manager) NewLock(credential, name string) string {
	m.lab.t.Helper()
	return m.Must("0006-201-01", Call{Method: http.MethodPost, Path: "/v1/locks", Credential: credential,
		Body: Settings{"name": name, "description": "A lock of the proof"}}).Text("lock")
}

func (m *Manager) Publish(credential, lock, description string, policy Policy, copyData bool) int {
	m.lab.t.Helper()
	answer := m.Must("000f-201-01", Call{Method: http.MethodPost, Path: "/v1/locks/" + lock + "/policy", Credential: credential,
		Body: Form{"description": description, "file": policy.File, "contract": policy.Contract, "copy_data": fmt.Sprint(copyData)}})
	var published struct{ Version int }
	answer.Read(&published)
	return published.Version
}

func dataPath(lock string, version int, dataSet string) string {
	return fmt.Sprintf("/v1/locks/%s/policy/%d/data/%s", lock, version, dataSet)
}

func (m *Manager) Revision(credential, lock string, version int, dataSet string) string {
	m.lab.t.Helper()
	return m.Must("000h-200-01", Call{Method: http.MethodGet, Path: dataPath(lock, version, dataSet), Credential: credential,
		Query: url.Values{"key": {"-"}}}).Text("revision")
}

func (m *Manager) Change(credential, lock string, version int, dataSet string, change Change) Answer {
	m.lab.t.Helper()
	if change.Revision == "" {
		change.Revision = m.Revision(credential, lock, version, dataSet)
	}
	return m.Must("000i-200-01", Call{Method: http.MethodPatch, Path: dataPath(lock, version, dataSet), Credential: credential, Body: change})
}

func (m *Manager) Fill(credential, lock string, version int, dataSet string, entries ...Entry) {
	m.lab.t.Helper()
	m.Change(credential, lock, version, dataSet, Change{ReplaceAll: true, Put: entries})
}

func (m *Manager) Switch(credential, lock string, version int) {
	m.lab.t.Helper()
	m.Must("000p-200-01", Call{Method: http.MethodPut, Path: "/v1/locks/" + lock + "/version", Credential: credential, Body: Settings{"version": version}})
}

func (m *Manager) Allow(owner string, lock string, app App, access string) {
	m.lab.t.Helper()
	path, body := "/v1/locks/"+lock+"/associations/"+app.ID, Settings{"access": access}
	m.Must("000c-200-02", Call{Method: http.MethodPut, Path: path, Credential: app.Secret, Body: body})
	m.Must("000c-200-01", Call{Method: http.MethodPut, Path: path, Credential: owner, Body: body})
}
