package e2e

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	bills        = "lock_bills"
	mostQuestion = 64 << 10
)

var (
	stops    = returns("[][0]")
	neverEnd = lab.Policy{Contract: noContract, File: `FACTS = {}

def evaluate(input, data):
    for i in range(1000000000):
        pass
    return True
`}
)

func versions(policies ...lab.Policy) []lab.Version {
	var all []lab.Version
	for i, policy := range policies {
		all = append(all, lab.Version{Number: int64(i + 1), Policy: policy})
	}
	return all
}

func ask(lock string, version any, user string) lab.Question {
	return lab.Question{Lock: lock, Version: version, Caller: user, Facts: acme}
}

func standaloneAnswers(t *testing.T, l *lab.Lab, w *watcher) {
	n := l.NewStandalone("node", lab.Settings{"limits": lab.Settings{
		"decision_time": "2s", "decision_steps": 100000000, "decisions_at_once": 1, "wait_when_busy": "1ms",
	}})
	n.Start()
	c := caller{t, l, n.URL}
	app, stranger := l.NewAppAlone("app_one"), l.NewAppAlone("app_two")
	question := func(state, pass string, body any) lab.Answer {
		t.Helper()
		return c.want(state, pass, "POST /v1/decisions", body)
	}
	load := func(state, admin string, header http.Header, body any) {
		t.Helper()
		answer := l.Do(n.URL, lab.Call{Method: "PUT", Path: "/v1/bundle", Credential: admin, Header: header, Body: body})
		if answer.State != "p2pd-"+state {
			t.Errorf("the load gives %d %s, wanted %s", answer.Status, answer.Body, state)
		}
	}
	c.want("", "", "GET /health", nil)
	question("0001-503-0c", app.Pass, ask(bills, 1, "42"))
	if empty := c.want("0002-200-01", n.Admin, "GET /v1/bundle", nil); empty.Header.Get("ETag") != `"0-0"` {
		t.Errorf("the ETag of an empty node is %s", empty.Header.Get("ETag"))
	}

	all := versions(admins, admins, stops, neverEnd)
	all[0].Data = map[string][]lab.Entry{"roles": {role("42", "admin")}}
	document := lab.Document(
		lab.Lock{ID: bills, Apps: []lab.App{app}, Versions: all},
		lab.Lock{ID: "lock_other", Apps: []lab.App{stranger}, Current: 1, Versions: versions(everyone)},
	)
	load("0003-401-02", app.Pass, nil, document)
	load("0003-400-00", n.Admin, nil, `{"apps": [], "locks": [], "more": 1}`)
	load("0003-422-05", n.Admin, nil, lab.Document(lab.Lock{ID: bills, Apps: []lab.App{app}, Versions: versions(broken)}))
	load("0003-412-04", n.Admin, http.Header{"If-Match": {`"1-1"`}}, document)
	load("0003-200-01", n.Admin, http.Header{"If-Match": {`"0-0"`}}, document)
	c.want("0002-401-02", "", "GET /v1/bundle", nil)
	dump := c.want("0002-200-01", n.Admin, "GET /v1/bundle", nil)
	load("0003-200-01", n.Admin, http.Header{"If-Match": {dump.Header.Get("ETag")}}, dump.Body)
	n.WaitHealth("healthy")
	c.want("", "", "GET /health", nil)

	if answer := question("0001-200-01", app.Pass, ask(bills, 1, "42")); answer.Output() != "true" {
		t.Errorf("caller 42 gets %s", answer.Body)
	}
	question("0001-400-00", app.Pass, `{"lock": "lock_bills", "version": 1, "caller": "42", "caller": "43"}`)
	question("0001-401-02", "", ask(bills, 1, "42"))
	question("0001-401-02", n.Admin, ask(bills, 1, "42"))
	question("0001-403-03", stranger.Pass, ask(bills, 9, "42"))
	question("0001-403-03", stranger.Pass, ask(bills, "current", "42"))
	question("0001-404-04", app.Pass, ask("lock_unknown", 1, "42"))
	if missing := question("0001-404-05", app.Pass, ask(bills, 9, "42")); fieldsOf(missing.Body)["highest_version"] != 4.0 {
		t.Errorf("the node does not name version 4 as the highest one: %s", missing.Body)
	}
	question("0001-404-0d", app.Pass, ask(bills, "current", "42"))
	question("0001-422-06", app.Pass, lab.Question{Lock: bills, Version: 1, Caller: "42"})
	hidden := ask(bills, 1, "42")
	hidden.Facts = object{"organization": "acme", "month": 5}
	if answer := question("0001-200-01", app.Pass, hidden); !strings.Contains(answer.Text("message"), "did not see the fact month") {
		t.Errorf("the answer does not name the hidden fact: %s", answer.Body)
	}
	hidden.Facts = object{"organization": "acme", "week": 1, "month": 5}
	if answer := question("0001-200-01", app.Pass, hidden); !strings.Contains(answer.Text("message"), "did not see the facts month, week") {
		t.Errorf("the answer does not name both hidden facts: %s", answer.Body)
	}
	hidden.Facts = object{"organisation": "acme"}
	question("0001-422-06", app.Pass, hidden)
	padded := func(size int) string {
		return fmt.Sprintf("%-*s", size, `{"lock":"lock_bills","version":1,"caller":"42","facts":{"organization":"acme"}}`)
	}
	question("0001-200-01", app.Pass, padded(mostQuestion))
	if answer := question("0001-400-00", app.Pass, padded(mostQuestion+1)); answer.Text("message") != "The question is larger than 64 KiB." {
		t.Errorf("a question that is too large gets %s", answer.Body)
	}
	question("0001-401-02", stranger.Pass+"x", padded(mostQuestion+1))
	question("0001-422-07", app.Pass, ask(bills, 2, "42"))
	question("0001-422-09", app.Pass, ask(bills, 3, "42"))
	question("0001-200-01", stranger.Pass, ask("lock_other", "current", "42"))

	slow := make(chan lab.Answer)
	go func() {
		answer, _ := l.Try(n.URL, lab.Call{Method: "POST", Path: "/v1/decisions", Credential: app.Pass, Body: ask(bills, 4, "42")})
		slow <- answer
	}()
	if !lab.Until(time.Second, func() bool {
		answer, _ := l.Try(n.URL, lab.Call{Method: "POST", Path: "/v1/decisions", Credential: app.Pass, Body: ask(bills, 1, "42")})
		return answer.State == "p2pd-0001-429-0b"
	}) {
		t.Error("the node never says that it is busy")
	}
	if answer := <-slow; answer.State != "p2pd-0001-422-0a" {
		t.Errorf("the endless policy gives %d %s", answer.Status, answer.Body)
	}

	saved := n.DataFolder() + "/standalone"
	if err := os.Chmod(saved, 0o500); err != nil {
		t.Fatal(err)
	}
	load("0003-200-06", n.Admin, nil, document)
	n.WaitHealth("degraded", "The node cannot save its bundle.")
	c.want("", "", "GET /health", nil)
	if err := os.Chmod(saved, 0o700); err != nil {
		t.Fatal(err)
	}
	load("0003-200-01", n.Admin, nil, document)
	n.WaitHealth("healthy")
	w.checkNodeRecords(l, n)
}

func pullingAnswers(t *testing.T, l *lab.Lab, w *watcher) {
	app := l.NewAppAlone("app_one")
	all := versions(everyone, broken)
	document := lab.Document(lab.Lock{ID: bills, Apps: []lab.App{app}, Current: 1, Versions: all})
	l.PutBundle(document, 1)
	n := l.NewNode("node", nil)
	n.Storage.Set(func(r lab.Request) lab.Act {
		if r.Method != http.MethodGet || r.Bucket != lab.Bundles {
			t.Errorf("a node sends %s %s/%s to the storage", r.Method, r.Bucket, r.Object)
		}
		return lab.Act{}
	})
	n.Start()
	c := caller{t, l, n.URL}
	n.WaitHealth("degraded", "The node cannot load one (1) policy.")
	c.want("", "", "GET /health", nil)
	c.want("0003-409-03", n.Admin, "PUT /v1/bundle", document)
	c.want("0002-200-01", n.Admin, "GET /v1/bundle", nil)
	c.want("0001-422-08", app.Pass, "POST /v1/decisions", ask(bills, 2, "42"))
	c.want("0001-200-01", app.Pass, "POST /v1/decisions", ask(bills, "current", "42"))
	w.checkNodeRecords(l, n)
}

func plainAnswers(t *testing.T, l *lab.Lab, _ *watcher) {
	l.Watch = nil
	m := l.StartManager(nil)
	n := l.StartNode("node", nil)
	for _, c := range []struct {
		address, line string
		status        int
	}{
		{n.URL, "GET /", 404}, {n.URL, "POST /v1/bundle/pull", 404}, {n.URL, "GET /v1/decisions", 405},
		{n.URL, "POST /v1/apps", 404}, {n.Local, "POST /v1/decisions", 404}, {n.Local, "GET /v1/bundle", 404},
		{m.URL, "GET /", 404}, {m.URL, "POST /v1/state/compare", 404}, {m.Local, "POST /v1/state/compare", 404}, {m.URL, "GET /v1/bundle/release", 405},
		{m.URL, "POST /v1/storage/clean", 404}, {m.URL, "POST /v1/log/send", 404}, {m.URL, "POST /v1/decisions", 404},
		{m.URL, "PUT /v1/apps", 405}, {m.Local, "GET /v1/apps", 404},
	} {
		method, path, _ := strings.Cut(c.line, " ")
		answer := l.Do(c.address, lab.Call{Method: method, Path: path, Body: "{}"})
		if answer.Status != c.status || len(answer.Body) != 0 {
			t.Errorf("%s at %s gives %d %q, wanted %d without a body", c.line, c.address, answer.Status, answer.Body, c.status)
		}
		if answer.Header.Get("Connection") != "close" {
			t.Errorf("%s at %s leaves the connection open", c.line, c.address)
		}
	}
	for _, c := range []struct{ address, operation, state string }{
		{n.Local, lab.PullBundle, "p2pd-0004-200-01"}, {n.Local, lab.SendRecords, "p2pd-0005-200-01"},
		{m.Local, lab.CleanStorage, "p2pm-000r-200-01"}, {m.Local, lab.SendLog, "p2pm-000s-200-01"},
	} {
		if answer := l.Do(c.address, lab.Call{Method: "POST", Path: c.operation}); answer.State != c.state {
			t.Errorf("%s gives %d %s, wanted %s", c.operation, answer.Status, answer.Body, c.state)
		}
	}
	if answer := m.CallLocal(lab.ReleaseBundle); answer.State != "p2pm-000y-200-01" && answer.State != "p2pm-000y-200-04" {
		t.Errorf("a release for the scheduler gives %d %s", answer.Status, answer.Body)
	}
}
