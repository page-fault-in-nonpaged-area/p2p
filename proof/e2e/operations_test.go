package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

func TestEveryOperation(t *testing.T) {
	t.Parallel()
	var mutex sync.Mutex
	states := map[string]bool{}
	t.Run("in", func(t *testing.T) {
		for name, scenario := range map[string]func(*testing.T, *lab.Lab, *watcher){
			"p2p-m":                       managerAnswers,
			"p2p-m with low limits":       limitAnswers,
			"p2p-m without its storage":   outageAnswers,
			"a standalone node":           standaloneAnswers,
			"a node with a storage":       pullingAnswers,
			"addresses outside of an API": plainAnswers,
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				l, w := newLab(t)
				scenario(t, l, w)
				mutex.Lock()
				defer mutex.Unlock()
				for _, state := range w.reached() {
					states[state] = true
				}
			})
		}
	})
	for _, name := range []string{"p2p-d.openapi.yml", "p2p-m.openapi.yml"} {
		missing, all := 0, 0
		for _, operation := range readAPI(t, name).Operations {
			for _, state := range operation.States {
				all++
				if !states[state] {
					missing++
					t.Errorf("%s of %s is not reached", state, operation.ID)
				}
			}
		}
		t.Logf("%s: %d of %d states reached", name, all-missing, all)
	}
}

type caller struct {
	t       *testing.T
	lab     *lab.Lab
	address string
}

func (c caller) want(state, credential, line string, body any) lab.Answer {
	c.t.Helper()
	method, path, _ := strings.Cut(line, " ")
	answer := c.lab.Do(c.address, lab.Call{Method: method, Path: path, Credential: credential, Body: body})
	if state != "" && !strings.HasSuffix(answer.State, "-"+state) {
		c.t.Errorf("%s gives %d %.500s, wanted %s", line, answer.Status, answer.Body, state)
	}
	return answer
}

func (c caller) shows(credential, path, field, wanted string) {
	c.t.Helper()
	answer := c.lab.Do(c.address, lab.Call{Method: "GET", Path: path, Credential: credential})
	var value any
	if err := json.Unmarshal([]byte(wanted), &value); err != nil {
		c.t.Fatal(err)
	}
	if got := fieldsOf(answer.Body)[field]; !reflect.DeepEqual(got, value) {
		c.t.Errorf("%s shows the %s %v, wanted %s", path, field, got, wanted)
	}
}

type object = map[string]any

func form(description string, policy lab.Policy, more ...string) lab.Form {
	f := lab.Form{"description": description, "file": policy.File, "contract": policy.Contract}
	for i := 0; i < len(more); i += 2 {
		f[more[i]] = more[i+1]
	}
	return f
}

func fiftyPairs() map[string]string {
	pairs := map[string]string{}
	for i := range 50 {
		pairs[fmt.Sprint("key", i)] = "value"
	}
	return pairs
}

func managerAnswers(t *testing.T, l *lab.Lab, w *watcher) {
	m := l.StartManager(nil)
	c := caller{t, l, m.URL}
	a, b, gone := m.NewApp("a1"), m.NewApp("b1"), m.NewApp("gone")
	node := l.NewNode("only-for-its-admin-secret", nil)
	lock := m.NewLock(a.Secret, "Bills")
	path := "/v1/locks/" + lock

	c.want("0001-400-00", "", "POST /v1/apps", `{}`)
	c.want("0001-400-02", "", "POST /v1/apps", `{"name": "x", "metadata": {"owner": {}}}`)
	full := c.want("0001-201-01", "", "POST /v1/apps", object{"name": "full", "metadata": fiftyPairs()})
	c.want("0002-422-09", full.Text("secret"), "PATCH /v1/apps/"+full.Text("app")+"?key=more", object{"value": "x"})
	c.want("0004-200-01", m.Master, "GET /v1/apps", nil)
	c.want("0004-200-05", a.Secret, "GET /v1/apps", nil)
	c.want("0004-403-03", a.DataPass, "GET /v1/apps", nil)
	c.want("0005-200-01", a.Secret, "GET /v1/apps/"+a.ID, nil)
	c.want("0005-403-03", a.Secret, "GET /v1/apps/"+b.ID, nil)
	c.want("0005-403-06", a.DataPass, "GET /v1/apps/"+a.ID, nil)
	c.want("0005-404-04", m.Master, "GET /v1/apps/app_unknown", nil)
	c.want("0002-200-01", a.Secret, "PATCH /v1/apps/"+a.ID+"?key=team", object{"value": "x"})
	c.shows(a.Secret, "/v1/apps/"+a.ID, "metadata", `{"team":"x"}`)
	c.want("0002-200-08", a.Secret, "PATCH /v1/apps/"+a.ID+"?key=team", object{"value": ""})
	c.shows(a.Secret, "/v1/apps/"+a.ID, "metadata", `{}`)
	c.want("0002-400-02", a.Secret, "PATCH /v1/apps/"+a.ID+"?key=team", `{"value": {}}`)
	c.want("0002-403-04", a.Secret, "PATCH /v1/apps/"+b.ID+"?key=team", object{"value": "x"})
	c.want("0002-403-0a", a.DataPass, "PATCH /v1/apps/"+a.ID+"?key=team", object{"value": "x"})
	c.want("0002-404-05", m.Master, "PATCH /v1/apps/app_unknown?key=team", object{"value": "x"})

	c.want("0006-400-02", a.Secret, "POST /v1/locks", `{"name": "x", "description": "x", "metadata": {"owner": 1}}`)
	c.want("0006-403-04", a.DataPass, "POST /v1/locks", object{"name": "x", "description": "x"})
	fullLock := c.want("0006-201-01", a.Secret, "POST /v1/locks", object{"name": "full", "description": "x", "metadata": fiftyPairs()}).Text("lock")
	c.want("0007-422-09", a.Secret, "PATCH /v1/locks/"+fullLock+"?key=more", object{"value": "x"})
	c.want("0007-200-01", a.Secret, "PATCH "+path+"?key=team", object{"value": "x"})
	c.shows(a.Secret, path, "metadata", `{"team":"x"}`)
	c.want("0007-200-08", a.Secret, "PATCH "+path+"?key=team", object{"value": ""})
	c.shows(a.Secret, path, "metadata", `{}`)
	c.want("0007-400-02", a.Secret, "PATCH "+path+"?key=team", `{"value": 5}`)
	c.want("0007-403-04", b.Secret, "PATCH "+path+"?key=team", object{"value": "x"})
	c.want("0007-403-0a", a.PublishPass, "PATCH "+path+"?key=team", object{"value": "x"})
	c.want("0007-404-05", m.Master, "PATCH /v1/locks/lock_unknown?key=team", object{"value": "x"})

	c.want("000f-201-01", a.PublishPass, "POST "+path+"/policy", form("First.", admins))
	c.want("000f-200-02", a.Secret, "POST "+path+"/policy", form("First.", admins))
	c.want("000f-403-04", b.Secret, "POST "+path+"/policy", form("First.", admins))
	c.want("000f-403-0b", a.DataPass, "POST "+path+"/policy", form("First.", admins))
	c.want("000f-404-05", m.Master, "POST /v1/locks/lock_unknown/policy", form("First.", admins))
	c.want("000f-404-0c", a.Secret, "POST "+path+"/policy", lab.Form{"description": "x", "shared_policy": "policy_unknown"})
	c.want("000f-422-07", a.Secret, "POST "+path+"/policy", form("Broken.", broken))
	c.want("000e-200-01", a.DataPass, "GET "+path+"/policy/1", nil)
	c.want("000e-403-03", b.Secret, "GET "+path+"/policy/1", nil)
	c.want("000e-403-06", a.PublishPass, "GET "+path+"/policy/1", nil)
	c.want("000e-404-04", a.Secret, "GET "+path+"/policy/9", nil)
	if file := c.want("000n-200-01", a.Secret, "GET "+path+"/policy/1/file", nil); string(file.Body) != admins.File {
		t.Errorf("the file of version 1 is %q", file.Body)
	}
	c.want("000n-403-03", b.Secret, "GET "+path+"/policy/1/file", nil)
	c.want("000n-403-04", a.PublishPass, "GET "+path+"/policy/1/file", nil)
	c.want("000n-404-05", a.Secret, "GET "+path+"/policy/9/file", nil)

	data := path + "/policy/1/data/roles"
	c.want("000p-409-08", a.Secret, "PUT "+path+"/version", object{"version": 1})
	early := m.Revision(a.Secret, lock, 1, "roles")
	three := `[{"key":["acme","42"],"value":["admin"]},{"key":["acme","43"],"value":["helper"]},{"key":["acme","44"],"value":["viewer"]}]`
	c.want("000i-200-0c", a.Secret, "PATCH "+data, lab.Change{Revision: early, Put: []lab.Entry{role("42", "admin")}})
	m.Fill(a.Secret, lock, 1, "roles", role("42", "admin"), role("43", "helper"), role("44", "viewer"))
	now := c.want("000h-200-01", a.DataPass, "GET "+data, nil).Text("revision")
	c.want("000h-403-03", b.Secret, "GET "+data, nil)
	c.want("000h-403-06", a.PublishPass, "GET "+data, nil)
	c.want("000h-404-04", a.Secret, "GET "+path+"/policy/1/data/unknown", nil)
	c.want("000i-200-0b", a.DataPass, "PATCH "+data, lab.Change{Revision: now, Remove: [][]string{{"42", "acme"}}})
	c.want("000i-403-03", b.DataPass, "PATCH "+data, lab.Change{Revision: now, Remove: [][]string{{"acme", "42"}}})
	c.want("000i-403-0d", a.PublishPass, "PATCH "+data, lab.Change{Revision: now, Remove: [][]string{{"acme", "42"}}})
	c.want("000i-404-04", a.Secret, "PATCH "+path+"/policy/1/data/unknown", lab.Change{Revision: now, Remove: [][]string{{"acme", "42"}}})
	now = m.Revision(a.Secret, lock, 1, "roles")
	c.shows(a.Secret, data, "entries", three)
	c.want("000i-409-05", a.Secret, "PATCH "+data, lab.Change{Revision: now, ReplaceAll: true, Put: []lab.Entry{role("42", "admin")}})
	c.want("000i-409-06", a.Secret, "PATCH "+data, lab.Change{Revision: early, Put: []lab.Entry{role("42", "viewer")}})
	c.want("000i-422-07", a.Secret, "PATCH "+data, lab.Change{Revision: now, Put: []lab.Entry{{Key: []string{"acme", "42"}, Value: "admin"}}})

	c.want("000p-200-01", a.Secret, "PUT "+path+"/version", object{"version": 1})
	c.want("000p-200-02", a.Secret, "PUT "+path+"/version", object{"version": 1})
	c.want("000g-409-08", a.Secret, "DELETE "+path+"/policy/1", nil)
	c.want("000p-200-03", a.Secret, "PUT "+path+"/version", `{"version": null}`)
	c.want("000p-403-05", b.Secret, "PUT "+path+"/version", object{"version": 1})
	c.want("000p-403-06", a.PublishPass, "PUT "+path+"/version", object{"version": 1})
	c.want("000p-404-07", a.Secret, "PUT "+path+"/version", object{"version": 9})

	associations := path + "/associations/"
	c.want("000c-200-02", b.Secret, "PUT "+associations+b.ID, object{"access": "read", "reason": "Tests"})
	c.want("000c-200-01", a.Secret, "PUT "+associations+b.ID, object{"access": "read"})
	c.want("000c-200-0c", b.Secret, "PUT "+associations+b.ID, object{"access": "use"})
	c.want("000c-403-04", b.Secret, "PUT "+associations+a.ID, object{"access": "use"})
	c.want("000c-403-05", a.Secret, "PUT "+associations+b.ID, object{"access": "owner"})
	c.want("000c-403-0b", b.DataPass, "PUT "+associations+b.ID, object{"access": "owner"})
	c.want("000c-404-06", b.Secret, "PUT /v1/locks/lock_unknown/associations/"+b.ID, object{"access": "use"})
	c.want("000b-200-01", m.Master, "GET /v1/associations", nil)
	c.want("000b-200-05", a.Secret, "GET /v1/associations?pending=true", nil)
	c.want("000b-403-03", a.DataPass, "GET /v1/associations", nil)
	c.want("0009-200-01", m.Master, "GET /v1/locks", nil)
	c.want("0009-200-05", b.DataPass, "GET /v1/locks", nil)
	c.want("0009-403-06", b.PublishPass, "GET /v1/locks", nil)
	c.want("000a-200-01", b.DataPass, "GET "+path, nil)
	c.want("000a-403-03", gone.Secret, "GET "+path, nil)
	c.want("000a-403-06", b.PublishPass, "GET "+path, nil)
	c.want("000a-404-04", m.Master, "GET /v1/locks/lock_unknown", nil)
	c.want("000d-403-03", b.Secret, "DELETE "+associations+a.ID, nil)
	c.want("000d-403-07", a.Secret, "DELETE "+associations+a.ID, nil)
	c.want("000d-403-08", a.DataPass, "DELETE "+associations+b.ID, nil)
	c.want("000d-200-01", b.Secret, "DELETE "+associations+b.ID, nil)
	c.want("000d-404-04", b.Secret, "DELETE "+associations+b.ID, nil)

	shared := lab.Form{"name": "Admins", "description": "Admins enter.", "file": admins.File, "contract": admins.Contract}
	policy := "/v1/shared_policies/" + c.want("000j-201-01", a.Secret, "POST /v1/shared_policies", shared).Text("shared_policy")
	c.want("000j-200-02", a.Secret, "POST /v1/shared_policies", shared)
	c.want("000j-403-04", a.PublishPass, "POST /v1/shared_policies", shared)
	c.want("000j-422-05", a.Secret, "POST /v1/shared_policies", lab.Form{"name": "x", "description": "x", "file": broken.File, "contract": noContract})
	c.want("000k-200-01", b.Secret, "GET /v1/shared_policies?app="+a.ID, nil)
	c.want("000k-403-04", b.DataPass, "GET /v1/shared_policies", nil)
	c.want("000l-200-01", b.Secret, "GET "+policy, nil)
	c.want("000l-403-03", b.DataPass, "GET "+policy, nil)
	c.want("000l-404-04", b.Secret, "GET /v1/shared_policies/policy_unknown", nil)
	c.want("000o-200-01", b.Secret, "GET "+policy+"/file", nil)
	c.want("000o-403-03", b.DataPass, "GET "+policy+"/file", nil)
	c.want("000o-404-04", b.Secret, "GET /v1/shared_policies/policy_unknown/file", nil)
	c.want("000f-201-01", a.Secret, "POST "+path+"/policy", lab.Form{"description": "Shared.", "shared_policy": strings.TrimPrefix(policy, "/v1/shared_policies/"), "copy_data": "true"})
	c.want("000e-200-01", a.Secret, "GET "+path+"/policy/2", nil)
	c.shows(a.Secret, path+"/policy/2", "description", `"Shared."`)
	c.shows(a.Secret, path+"/policy/2", "contract", admins.Contract)
	c.shows(a.Secret, path+"/policy/2/data/roles", "entries", three)
	c.want("000f-201-01", a.Secret, "POST "+path+"/policy", lab.Form{"description": "Built in.", "built_in": "caller_listed/1"})
	c.want("000e-200-01", a.Secret, "GET "+path+"/policy/3", nil)
	c.shows(a.Secret, path+"/policy/3", "built_in", `"caller_listed/1"`)
	c.want("000a-200-01", a.Secret, "GET "+path, nil)
	c.want("000m-403-03", b.Secret, "DELETE "+policy, nil)
	c.want("000m-403-04", a.DataPass, "DELETE "+policy, nil)

	refuseEverywhere(t, l, w, m, a, lock, strings.TrimPrefix(policy, "/v1/shared_policies/"), node.Admin)

	c.want("000m-200-01", a.Secret, "DELETE "+policy, nil)
	c.want("000m-404-05", a.Secret, "DELETE "+policy, nil)
	c.want("000g-403-03", b.Secret, "DELETE "+path+"/policy/1", nil)
	c.want("000g-403-07", a.PublishPass, "DELETE "+path+"/policy/1", nil)
	c.want("000g-200-01", a.Secret, "DELETE "+path+"/policy/1", nil)
	c.want("000g-404-04", a.Secret, "DELETE "+path+"/policy/1", nil)
	c.want("0008-403-03", b.Secret, "DELETE "+path, nil)
	c.want("0008-403-07", a.PublishPass, "DELETE "+path, nil)
	c.want("0008-200-01", a.Secret, "DELETE "+path, nil)
	c.want("0008-404-04", m.Master, "DELETE "+path, nil)
	c.want("0003-403-03", b.Secret, "DELETE /v1/apps/"+gone.ID, nil)
	c.want("0003-403-07", gone.DataPass, "DELETE /v1/apps/"+gone.ID, nil)
	c.want("0003-200-01", gone.Secret, "DELETE /v1/apps/"+gone.ID, nil)
	c.want("0003-404-04", m.Master, "DELETE /v1/apps/"+gone.ID, nil)
	l.Do(m.URL, lab.Call{Method: "GET", Path: "/health"})
	w.checkChangeRecords(l, m)
}

func requests(app lab.App, lock, shared string) map[string]lab.Call {
	path, policy := "/v1/locks/"+lock, "/v1/locks/"+lock+"/policy/1"
	return map[string]lab.Call{
		"create_app":              {Method: "POST", Path: "/v1/apps", Body: object{"name": "x"}},
		"list_apps":               {Method: "GET", Path: "/v1/apps"},
		"show_app":                {Method: "GET", Path: "/v1/apps/" + app.ID},
		"update_app":              {Method: "PATCH", Path: "/v1/apps/" + app.ID + "?key=team", Body: object{"value": "x"}},
		"delete_app":              {Method: "DELETE", Path: "/v1/apps/" + app.ID},
		"create_lock":             {Method: "POST", Path: "/v1/locks", Body: object{"name": "x", "description": "x"}},
		"list_locks":              {Method: "GET", Path: "/v1/locks"},
		"show_lock":               {Method: "GET", Path: path},
		"update_lock":             {Method: "PATCH", Path: path + "?key=team", Body: object{"value": "x"}},
		"delete_lock":             {Method: "DELETE", Path: path},
		"list_associations":       {Method: "GET", Path: "/v1/associations"},
		"set_access":              {Method: "PUT", Path: path + "/associations/" + app.ID, Body: object{"access": "use"}},
		"end_access":              {Method: "DELETE", Path: path + "/associations/" + app.ID},
		"show_policy":             {Method: "GET", Path: policy},
		"read_policy_file":        {Method: "GET", Path: policy + "/file"},
		"publish_policy":          {Method: "POST", Path: path + "/policy", Body: form("Next.", helpers)},
		"delete_policy":           {Method: "DELETE", Path: policy},
		"read_data":               {Method: "GET", Path: policy + "/data/roles"},
		"change_data":             {Method: "PATCH", Path: policy + "/data/roles", Body: lab.Change{Revision: "rev_x", Put: []lab.Entry{role("1", "x")}}},
		"set_current_version":     {Method: "PUT", Path: path + "/version", Body: object{"version": 1}},
		"share_policy":            {Method: "POST", Path: "/v1/shared_policies", Body: form("x", helpers, "name", "x")},
		"list_shared_policies":    {Method: "GET", Path: "/v1/shared_policies"},
		"show_shared_policy":      {Method: "GET", Path: "/v1/shared_policies/" + shared},
		"read_shared_policy_file": {Method: "GET", Path: "/v1/shared_policies/" + shared + "/file"},
		"delete_shared_policy":    {Method: "DELETE", Path: "/v1/shared_policies/" + shared},
	}
}

func eachRequest(t *testing.T, w *watcher, calls map[string]lab.Call, do func(id string, stateOf func(cause string) string, call lab.Call)) {
	t.Helper()
	for _, operation := range w.manager.Operations {
		if operation.ID == "check_health" {
			continue
		}
		call, there := calls[operation.ID]
		if !there {
			t.Errorf("this test has no request for the operation %s", operation.ID)
			continue
		}
		do(operation.ID, operation.StateOf, call)
	}
}

func refuseEverywhere(t *testing.T, l *lab.Lab, w *watcher, m *lab.Manager, app lab.App, lock, shared, admin string) {
	t.Helper()
	never := m.NewApp("never")
	m.Must("0003-200-01", lab.Call{Method: "DELETE", Path: "/v1/apps/" + never.ID, Credential: never.Secret})
	wrong := map[string][]string{
		"no credential": nil, "an app pass": {"Bearer " + app.Pass}, "an admin secret": {"Bearer " + admin},
		"a signing key": {"Bearer " + l.SigningKey}, "the secret of a deleted app": {"Bearer " + never.Secret},
		"the data pass of a deleted app": {"Bearer " + never.DataPass}, "another scheme": {"Basic " + app.Secret},
		"two credentials": {"Bearer " + app.Secret, "Bearer " + app.Secret}, "capital letters": {"Bearer " + strings.ToUpper(app.Secret)},
	}
	eachRequest(t, w, requests(app, lock, shared), func(id string, stateOf func(string) string, call lab.Call) {
		want := func(name, state string, call lab.Call) {
			if answer := m.Call(call); !strings.HasSuffix(answer.State, state) || answer.State == "" {
				t.Errorf("%s with %s gives %d %s, wanted %s", id, name, answer.Status, answer.Body, state)
			}
		}
		if id != "create_app" {
			for name, values := range wrong {
				call.Header = http.Header{"Authorization": values}
				want(name, stateOf("not_proven"), call)
			}
			call.Header = nil
		}
		call.Credential = app.Secret
		if call.Method != http.MethodGet {
			withBody := call
			withBody.Body = "{"
			want("a broken body", stateOf("bad_request"), withBody)
		}
		call.Path += map[bool]string{true: "&", false: "?"}[strings.Contains(call.Path, "?")] + "unknown=1"
		want("an unknown parameter", stateOf("bad_request"), call)
	})
}

func limitAnswers(t *testing.T, l *lab.Lab, _ *watcher) {
	m := l.StartManager(lab.Settings{"limits": lab.Settings{
		"apps": 3, "locks_per_app": 1, "lock_space_per_app": "1MiB", "shared_policies_per_app": 1,
	}})
	c := caller{t, l, m.URL}
	a, b, _ := m.NewApp("a1"), m.NewApp("b1"), m.NewApp("c1")
	c.want("0001-422-03", "", "POST /v1/apps", object{"name": "one too many"})
	lock := m.NewLock(a.Secret, "Bills")
	c.want("0006-422-06", a.Secret, "POST /v1/locks", object{"name": "x", "description": "x"})
	other := m.NewLock(b.Secret, "Other")
	c.want("000c-200-02", a.Secret, "PUT /v1/locks/"+other+"/associations/"+a.ID, object{"access": "owner"})
	c.want("000c-422-08", b.Secret, "PUT /v1/locks/"+other+"/associations/"+a.ID, object{"access": "owner"})
	m.Publish(a.Secret, lock, "First.", admins, false)
	m.Fill(a.Secret, lock, 1, "roles", manyRoles(6000, strings.Repeat("x", 80))...)
	c.want("000f-422-08", a.Secret, "POST /v1/locks/"+lock+"/policy", form("Twice the data.", helpers, "copy_data", "true"))
	c.want("000i-422-08", a.Secret, "PATCH /v1/locks/"+lock+"/policy/1/data/roles", lab.Change{
		Revision: m.Revision(a.Secret, lock, 1, "roles"), ReplaceAll: true, Put: manyRoles(12000, strings.Repeat("x", 80)),
	})
	busyWithLargeChanges(t, l, m.URL, a.Secret, "/v1/locks/"+lock+"/policy/1/data/roles")
	share := func(name string) lab.Form { return form("x", admins, "name", name) }
	c.want("000j-201-01", a.Secret, "POST /v1/shared_policies", share("One"))
	c.want("000j-422-06", a.Secret, "POST /v1/shared_policies", share("Two"))
}

func busyWithLargeChanges(t *testing.T, l *lab.Lab, address, credential, path string) {
	t.Helper()
	change := lab.Call{Method: "PATCH", Path: path, Credential: credential}
	send := func() *lab.Half { return l.SendHalf(address, change, bytes.Repeat([]byte(" "), 1100000)) }
	if !lab.Until(patience, func() bool {
		first, second, third := send(), send(), send()
		defer second.Close()
		third.End()
		if _, answered := third.Answer(time.Second); answered {
			first.Close()
			return false
		}
		first.Close()
		answer, _ := third.Answer(patience)
		return answer.State == "p2pm-000i-503-0e"
	}) {
		t.Error("no change waits behind two other large ones")
	}
}

func manyRoles(count int, role string) []lab.Entry {
	entries := make([]lab.Entry, count)
	for i := range entries {
		entries[i] = lab.Entry{Key: []string{"acme", fmt.Sprint(i)}, Value: []string{role}}
	}
	return entries
}

func outageAnswers(t *testing.T, l *lab.Lab, w *watcher) {
	m := l.StartManager(nil)
	a, victim := m.NewApp("a1"), m.NewApp("victim")
	lock, lost := m.NewLock(a.Secret, "Bills"), m.NewLock(a.Secret, "Lost")
	m.Publish(a.Secret, lock, "First.", admins, false)
	m.Fill(a.Secret, lock, 1, "roles", role("42", "admin"))
	m.Publish(a.Secret, lock, "Second.", helpers, true)
	m.Allow(a.Secret, lock, victim, "use")
	other, leaves := m.NewApp("other"), m.NewApp("leaves")
	share := lab.Call{Method: "POST", Path: "/v1/shared_policies", Credential: a.Secret, Body: form("x", admins, "name", "Old")}
	shared := m.Must("000j-201-01", share).Text("shared_policy")

	calls := requests(a, lock, shared)
	for id, call := range map[string]lab.Call{
		"delete_app":    {Method: "DELETE", Path: "/v1/apps/" + leaves.ID, Credential: leaves.Secret},
		"delete_lock":   {Method: "DELETE", Path: "/v1/locks/" + lost},
		"set_access":    {Method: "PUT", Path: "/v1/locks/" + lock + "/associations/" + other.ID, Credential: m.Master, Body: object{"access": "read"}},
		"end_access":    {Method: "DELETE", Path: "/v1/locks/" + lock + "/associations/" + victim.ID},
		"delete_policy": {Method: "DELETE", Path: "/v1/locks/" + lock + "/policy/2"},
		"change_data": {Method: "PATCH", Path: "/v1/locks/" + lock + "/policy/1/data/roles",
			Body: lab.Change{Revision: m.Revision(a.Secret, lock, 1, "roles"), Remove: [][]string{{"acme", "42"}}}},
	} {
		calls[id] = call
	}
	for id, call := range calls {
		if call.Credential == "" {
			call.Credential = a.Secret
			calls[id] = call
		}
	}

	m.Storage.Cut()
	m.WaitHealth("not_ready", "p2p-m cannot reach the storage.")
	l.Do(m.URL, lab.Call{Method: "GET", Path: "/health"})
	eachRequest(t, w, calls, func(id string, stateOf func(string) string, call lab.Call) {
		if answer := m.Call(call); answer.State != "p2pm-"+stateOf("not_ready") {
			t.Errorf("%s without the storage gives %d %s", id, answer.Status, answer.Body)
		}
	})
	m.Storage.Open()
	m.WaitHealth("healthy")
	l.Do(m.URL, lab.Call{Method: "GET", Path: "/health"})

	before := len(changes(l, m))
	unknown := unclearSave(t, m, w, calls)
	m.WaitHealth("not_ready", "p2p-m cannot reach the storage.")
	m.Storage.Open()
	m.WaitHealth("healthy")
	lab.Until(patience, func() bool { return len(changes(l, m)) >= before+1+unknown })
	kinds := map[string]int{}
	for _, change := range changes(l, m)[before:] {
		kinds[change[0]["kind"].(string)]++
	}
	kinds["app_changed"]--
	if len(kinds) != unknown || slices.Max(slices.Collect(maps.Values(kinds))) != 1 || slices.Min(slices.Collect(maps.Values(kinds))) != 1 {
		t.Errorf("%d changes got outcome_unknown after one that got a success, and the log of changes has %v without that one", unknown, kinds)
	}
}

func unclearSave(t *testing.T, m *lab.Manager, w *watcher, calls map[string]lab.Call) int {
	t.Helper()
	const waiting = 2 * time.Second
	var mutex sync.Mutex
	saves, lost := 0, false
	first := make(chan struct{})
	m.Storage.Set(func(r lab.Request) lab.Act {
		if !r.Root() || r.Bucket != lab.OwnPart {
			return lab.Act{}
		}
		mutex.Lock()
		defer mutex.Unlock()
		if r.Method == http.MethodGet {
			return lab.Act{Drop: lost}
		}
		if saves++; saves == 1 {
			close(first)
			return lab.Act{Wait: waiting}
		}
		lost = true
		return lab.Act{Lose: true}
	})
	var group sync.WaitGroup
	group.Go(func() {
		m.Must("0002-200-01", lab.Call{Method: "PATCH", Path: calls["update_app"].Path + "2", Credential: calls["update_app"].Credential, Body: object{"value": "x"}})
	})
	<-first
	count := 0
	eachRequest(t, w, calls, func(id string, stateOf func(string) string, call lab.Call) {
		if stateOf("outcome_unknown") == "" {
			return
		}
		count++
		group.Go(func() {
			if answer := m.Call(call); answer.State != "p2pm-"+stateOf("outcome_unknown") {
				t.Errorf("%s with an unclear save gives %d %s", id, answer.Status, answer.Body)
			}
		})
	})
	group.Wait()
	return count
}
