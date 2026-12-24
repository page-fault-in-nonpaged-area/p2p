package lab

import (
	"os"
	"strings"
	"testing"
	"time"
)

var roles = Policy{
	File: `FACTS = {"organization": {"type": "text", "required": True}}
DATA = ["roles"]

def evaluate(input, data):
    return "admin" in data["roles"].get((input.facts["organization"], input.caller), [])
`,
	Contract: `{"roles": {"description": "Who has which role.", "key": ["organization", "user"], "value": {"type": "list", "items": {"type": "text"}}}}`,
}

func TestMain(m *testing.M) { os.Exit(Main(m)) }

func question(lock, caller string) Question {
	return Question{Lock: lock, Version: 1, Caller: caller, Facts: map[string]any{"organization": "acme"}}
}

func TestEverythingTogether(t *testing.T) {
	l := New(t)
	m := l.StartManager(nil)
	app := m.NewApp("bills")
	lock := m.NewLock(app.Secret, "Bills")
	m.Publish(app.Secret, lock, "Admins enter.", roles, false)
	m.Fill(app.Secret, lock, 1, "roles", Entry{Key: []string{"acme", "42"}, Value: []string{"admin"}})
	n := l.StartNode("node", nil)
	n.WaitBundle(m.Newest())
	if answer := n.Ask(app.Pass, question(lock, "42")); answer.State != "p2pd-0001-200-01" || answer.Output() != "true" {
		t.Fatalf("the node says %d %s", answer.Status, answer.Body)
	}
	if answer := n.Ask(app.Pass, question(lock, "43")); answer.Output() != "false" {
		t.Fatalf("the node says %d %s", answer.Status, answer.Body)
	}

	n.WaitSaved()
	n.Storage.Cut()
	n.WaitHealth("degraded", "The node cannot reach the storage.")
	m.WaitHealth("healthy")
	n.Restart()
	if answer := n.Ask(app.Pass, question(lock, "42")); answer.Output() != "true" {
		t.Fatalf("the cut off node says %d %s", answer.Status, answer.Body)
	}
	n.Storage.Open()
	n.WaitHealth("healthy")

	n.Kill()
	n.Start()
	n.WaitHealth("healthy")
	n.Stop()
	if !Until(followLimit, func() bool { return len(l.Receiver.Records("manage")) >= 5 }) {
		t.Error("p2p-m does not send its log of changes")
	}
	m.Stop()
	if got := len(l.Receiver.Records("node")); got != 3 {
		t.Errorf("the receiver has %d records of the node, wanted 3", got)
	}
	if got := len(l.Receiver.Records("manage")); got != 5 {
		t.Errorf("the receiver has %d records of p2p-m, wanted 5:\n%s", got, l.Receiver.Text("manage"))
	}
}

func TestStandaloneNode(t *testing.T) {
	l := New(t)
	n := l.NewStandalone("alone", nil)
	n.Start()
	n.WaitHealth("not_ready", "The node has no bundle. Load one.")
	app := l.NewAppAlone("app_alone")
	lock := Lock{ID: "lock_alone", Apps: []App{app}, Versions: []Version{{Number: 1, Policy: roles,
		Data: map[string][]Entry{"roles": {{Key: []string{"acme", "42"}, Value: []string{"admin"}}}}}}}
	if answer := n.Load(Document(lock)); answer.State != "p2pd-0003-200-01" {
		t.Fatalf("the load gives %d %s", answer.Status, answer.Body)
	}
	if answer := n.Ask(app.Pass, question(lock.ID, "42")); answer.Output() != "true" {
		t.Fatalf("the node says %d %s", answer.Status, answer.Body)
	}
}

func TestBundleOfAnotherWriter(t *testing.T) {
	l := New(t)
	app := l.NewAppAlone("app_forged")
	lock := Lock{ID: "lock_forged", Apps: []App{app}, Versions: []Version{{Number: 1, Policy: Policy{File: "wrong(", Contract: "{}"}}}}
	l.PutBundle(Document(lock), 1)
	n := l.NewNode("node", nil)
	n.Start()
	n.WaitHealth("degraded", "The node cannot load one (1) policy.")
	if answer := n.Ask(app.Pass, question(lock.ID, "42")); answer.State != "p2pd-0001-422-08" {
		t.Fatalf("the node says %d %s", answer.Status, answer.Body)
	}
}

func TestGate(t *testing.T) {
	l := New(t)
	gate := l.Storage.newGate("test")
	l.Storage.PutRoot(Bundles, []byte("content"))
	call := Call{Method: "GET", Path: "/" + Bundles + "/" + storageRoot}
	if answer := l.Do(gate.URL, call); answer.Status != 403 {
		t.Errorf("without a key the storage gives %d", answer.Status)
	}
	gate.Set(func(r Request) Act {
		if !r.Root() || r.Bucket != Bundles {
			t.Errorf("the rule sees %s %s", r.Bucket, r.Object)
		}
		return Act{Status: 500, Wait: 100 * time.Millisecond}
	})
	begin := time.Now()
	if answer := l.Do(gate.URL, call); answer.Status != 500 || time.Since(begin) < 100*time.Millisecond {
		t.Errorf("the gate gives %d after %s", answer.Status, time.Since(begin))
	}
	for name, act := range map[string]Act{"drop": {Drop: true}, "lose": {Lose: true}} {
		gate.Set(func(Request) Act { return act })
		if _, err := l.Try(gate.URL, call); err == nil {
			t.Errorf("%s: an answer came", name)
		}
	}
	gate.Set(func(Request) Act { return Act{Change: func(reply *Reply) { reply.Body = []byte("changed") }} })
	if answer := l.Do(gate.URL, call); string(answer.Body) != "changed" {
		t.Errorf("the answer is %s", answer.Body)
	}
}

func TestTheEndOfALogHasOnlyCompleteLines(t *testing.T) {
	rest := strings.Repeat("x", toldAtTheEnd-1) + "\n"
	for log, wanted := range map[string]string{
		"short\n":                "short\n",
		"a line\n" + rest:        rest,
		"a line\nlong" + rest:    "",
		"cut\nkept\n" + rest[6:]: "kept\n" + rest[6:],
	} {
		if got := lastLines(log); got != wanted {
			t.Errorf("the end of %.20q is %.20q, wanted %.20q", log, got, wanted)
		}
	}
}
