package e2e

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

var countOfRoot = regexp.MustCompile(`"count":[0-9]+,`)

func TestEveryEndReachesTheNodes(t *testing.T) {
	t.Parallel()
	l, w := newLab(t)
	m := l.StartManager(nil)
	n := l.StartNode("node", nil)
	owner, asks := m.NewApp("owner"), m.NewApp("asks")
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.Secret, lock, "Everyone.", everyone, false)
	m.Switch(owner.Secret, lock, 1)
	now := func(step string, app lab.App, state string) {
		t.Helper()
		n.WaitBundle(m.Newest())
		for _, version := range []any{1, "current"} {
			if answer := n.Ask(app.Pass, ask(lock, version, "42")); answer.State != "p2pd-0001-"+state {
				t.Errorf("%s: version %v gives %d %s, wanted %s", step, version, answer.Status, answer.Body, state)
			}
		}
	}
	path := "/v1/locks/" + lock
	end := func(state, credential, path string) {
		t.Helper()
		m.Must(state, lab.Call{Method: "DELETE", Path: path, Credential: credential})
	}
	now("an app without access", asks, "403-03")
	m.Must("000c-200-02", access(lock, asks, asks.Secret, "use"))
	now("a request that waits", asks, "403-03")
	m.Must("000c-200-01", access(lock, asks, owner.Secret, "use"))
	now("access", asks, "200-01")
	end("000d-200-01", owner.Secret, path+"/associations/"+asks.ID)
	now("the end of the access", asks, "403-03")
	m.Must("000c-200-01", access(lock, asks, m.Master, "read"))
	now("access from the master key", asks, "200-01")
	end("0003-200-01", asks.Secret, "/v1/apps/"+asks.ID)
	now("the deletion of the app", asks, "401-02")
	listed := m.Must("000b-200-05", lab.Call{Method: "GET", Path: "/v1/associations?lock=" + lock, Credential: owner.Secret})
	if strings.Contains(string(listed.Body), asks.ID) {
		t.Errorf("the deleted app is still there: %s", listed.Body)
	}
	now("the deletion of another app", owner, "200-01")
	end("0008-200-01", owner.Secret, path)
	now("the deletion of the lock", owner, "404-04")
	w.checkChangeRecords(l, m)
	if !slices.ContainsFunc(changes(l, m), func(lines []map[string]any) bool {
		return lines[0]["kind"] == "app_deleted" && reflect.DeepEqual(lines[0]["locks"], []any{lock})
	}) {
		t.Error("no record says which lock the deleted app could use")
	}
	w.checkNodeRecords(l, n)
}

func TestNoRootTakesANodeBack(t *testing.T) {
	t.Parallel()
	l, _ := newLab(t)
	m := l.StartManager(nil)
	n := l.StartNode("node", nil)
	owner, asks := m.NewApp("owner"), m.NewApp("asks")
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.Secret, lock, "Everyone.", everyone, false)
	m.Allow(owner.Secret, lock, asks, "use")
	n.WaitBundle(m.Newest())
	if answer := n.Ask(asks.Pass, ask(lock, 1, "42")); answer.Output() != "true" {
		t.Fatalf("the app with access gets %s", answer.Body)
	}
	older := l.Storage.Root(lab.Bundles)
	m.Must("000d-200-01", lab.Call{Method: "DELETE", Path: "/v1/locks/" + lock + "/associations/" + asks.ID, Credential: owner.Secret})
	newest := m.Newest()
	n.WaitBundle(newest)
	n.WaitHealth("healthy")

	for _, c := range []struct {
		problem string
		root    []byte
	}{
		{"The node refused a bundle, because it is older than its own.", older},
		{"The node refused a bundle, because its signature is wrong.", changedRoot(t, older)},
		{"The node refused a bundle, because it belongs to another installation.", l.RootOfAnotherInstallation(l.Storage.Root(lab.Bundles))},
	} {
		n.Storage.Set(func(r lab.Request) lab.Act {
			if !r.Root() {
				return lab.Act{}
			}
			return lab.Act{Status: http.StatusOK, Change: func(reply *lab.Reply) {
				reply.Header, reply.Body = http.Header{"Etag": {strconv.Quote(c.problem)}}, c.root
			}}
		})
		n.WaitHealth("degraded", c.problem)
		health, err := n.Health()
		if answer := n.Ask(asks.Pass, ask(lock, 1, "42")); err != nil || health.Bundle != newest || answer.State != "p2pd-0001-403-03" {
			t.Errorf("%s The node then has the bundle %s, not %s, and answers %s (%v)", c.problem, health.Bundle, newest, answer.Body, err)
		}
		n.Storage.Open()
		n.WaitHealth("healthy")
	}
}

func changedRoot(t *testing.T, root []byte) []byte {
	t.Helper()
	envelope := fieldsOf(root)
	payload, err := base64.StdEncoding.DecodeString(envelope["payload"].(string))
	if err != nil {
		t.Fatal(err)
	}
	changed := countOfRoot.ReplaceAll(payload, []byte(`"count":999999,`))
	if bytes.Equal(changed, payload) {
		t.Fatalf("the root has no count: %s", payload)
	}
	envelope["payload"] = base64.StdEncoding.EncodeToString(changed)
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTakingAccessAway(t *testing.T) {
	t.Parallel()
	l, w := newLab(t)
	m := l.StartManager(nil)
	nodes := []*lab.Node{l.StartNode("node-1", nil), l.StartNode("node-2", nil)}
	owner, asks := m.NewApp("owner"), m.NewApp("asks")
	lock := m.NewLock(owner.Secret, "Bills")
	path := "/v1/locks/" + lock
	m.Publish(owner.Secret, lock, "Admins.", admins, false)
	m.Fill(owner.Secret, lock, 1, "roles", role("42", "admin", "helper"), role("43", "admin", "helper"))
	m.Publish(owner.Secret, lock, "Helpers.", helpers, true)
	m.Publish(owner.Secret, lock, "Admins again.", rolesPolicy("admin"), true)
	m.Switch(owner.Secret, lock, 3)
	m.Allow(owner.Secret, lock, asks, "use")

	answers := func(user string, version any) []string {
		var all []string
		for _, n := range nodes {
			answer := n.Ask(asks.Pass, ask(lock, version, user))
			if all = append(all, answer.State[len("p2pd-0001-"):]+" "+answer.Output()); answer.Status != 200 {
				all[len(all)-1] = answer.State[len("p2pd-0001-"):]
			}
		}
		return slices.Compact(all)
	}
	follow := func(user string, version any, wanted string) {
		t.Helper()
		var got []string
		if !lab.Until(10*time.Second, func() bool { got = answers(user, version); return slices.Equal(got, []string{wanted}) }) {
			t.Errorf("caller %s and version %v: the nodes answer %q after ten seconds, wanted %q", user, version, got, wanted)
		}
	}
	for _, version := range []any{1, 2, 3, "current"} {
		follow("42", version, "200-01 true")
	}

	stepIn := func(what string, wanted []string, do func()) {
		t.Helper()
		w.takeCalls()
		do()
		if calls := w.takeCalls(); !slices.Equal(calls, wanted) {
			t.Errorf("%s needs %q, wanted %q", what, calls, wanted)
		}
	}
	data := path + "/policy/1/data/roles"
	stepIn("the removal of an entry", []string{"GET " + data, "PATCH " + data}, func() {
		revision := m.Revision(m.Master, lock, 1, "roles")
		m.Must("000i-200-01", lab.Call{Method: "PATCH", Path: data, Credential: m.Master, Body: lab.Change{
			Revision: revision, AllVersions: true, Remove: [][]string{{"acme", "42"}},
		}})
	})
	for _, version := range []any{1, 2, 3, "current"} {
		follow("42", version, "200-01 false")
		follow("43", version, "200-01 true")
	}
	stepIn("the deletion of a version", []string{"DELETE " + path + "/policy/2"}, func() {
		m.Must("000g-200-01", lab.Call{Method: "DELETE", Path: path + "/policy/2", Credential: m.Master})
	})
	follow("43", 2, "404-05")
	follow("43", "current", "200-01 true")
	stepIn("the deletion of the current version", []string{"PUT " + path + "/version", "DELETE " + path + "/policy/3"}, func() {
		m.Must("000p-200-03", lab.Call{Method: "PUT", Path: path + "/version", Credential: m.Master, Body: `{"version": null}`})
		m.Must("000g-200-01", lab.Call{Method: "DELETE", Path: path + "/policy/3", Credential: m.Master})
	})
	follow("43", 3, "404-05")
	follow("43", "current", "404-0d")
	follow("43", 1, "200-01 true")
	w.checkChangeRecords(l, m)
	w.checkNodeRecords(l, nodes...)
}
