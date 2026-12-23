package faults

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	writers      = 50
	pairPolicy   = "FACTS = {}\nDATA = [\"marks\"]\nSTAMP = %d\n\ndef evaluate(input, data):\n    marks = data[\"marks\"]\n    return [STAMP, marks.get((input.caller, \"first\"), 0), marks.get((input.caller, \"second\"), 0)]\n"
	pairContract = `{"marks":{"description":"Two entries that always change together.","key":["user","place"],"value":{"type":"number"}}}`
	asksAtOnce   = 8

	neighboursOfEach = 60
	pauseOfAsking    = 2 * time.Millisecond
)

type pair struct {
	lab     *lab.Lab
	manager *lab.Manager
	node    *lab.Node
	app     lab.App
	lock    string
}

func managed(t *testing.T) *pair {
	t.Helper()
	l := lab.New(t)
	p := &pair{lab: l, manager: l.StartManager(nil)}
	p.app = p.manager.NewApp("changes")
	p.lock = p.manager.NewLock(p.app.Secret, "Changes")
	p.manager.Publish(p.app.Secret, p.lock, "The first one.", lab.Policy{File: fmt.Sprintf(pairPolicy, 1), Contract: pairContract}, false)
	p.manager.Fill(p.app.Secret, p.lock, 1, "marks", lab.Entry{Key: []string{"nobody", "first"}, Value: 0})
	p.manager.Switch(p.app.Secret, p.lock, 1)
	return p
}

func neighbours() []lab.Entry {
	entries := []lab.Entry{}
	for writer := range writers {
		for number := range neighboursOfEach {
			entries = append(entries, lab.Entry{Key: []string{neighbourOf(writer, number), "first"}, Value: number})
		}
	}
	return entries
}

func neighbourOf(writer, number int) string { return fmt.Sprintf("%s-%04d", nameOf(writer), number) }

type shown struct {
	stamp, first, second int64
	bundle               bundle.Number
	version              int64
}

func (p *pair) ask(caller string) (shown, error) {
	answer, err := p.lab.Try(p.node.URL, lab.Call{Method: http.MethodPost, Path: "/v1/decisions", Credential: p.app.Pass, Body: lab.Question{Lock: p.lock, Version: "current", Caller: caller}})
	if err != nil {
		return shown{}, err
	}
	var body struct {
		Output  []int64 `json:"output"`
		Version int64   `json:"version"`
		Bundle  string  `json:"bundle"`
	}
	if err := json.Unmarshal(answer.Body, &body); err != nil || answer.Status != 200 || len(body.Output) != 3 {
		return shown{}, fmt.Errorf("%d %s", answer.Status, answer.Body)
	}
	number, _ := bundle.ParseNumber(body.Bundle)
	return shown{body.Output[0], body.Output[1], body.Output[2], number, body.Version}, nil
}

func TestFault01ManagerIsDown(t *testing.T) {
	t.Parallel()
	p := managed(t)
	p.manager.Fill(p.app.Secret, p.lock, 1, "marks", lab.Entry{Key: []string{"a", "first"}, Value: 7}, lab.Entry{Key: []string{"a", "second"}, Value: 7})
	newest := p.manager.Newest()
	p.manager.Stop()
	p.node = p.lab.StartNode("node", nil)
	got, err := p.ask("a")
	if err != nil || got.first != 7 || got.second != 7 || got.bundle.String() != newest {
		t.Errorf("the node gives %+v %v, wanted 7 from %s", got, err, newest)
	}
}

func TestFault09ManyChangesOfManager(t *testing.T) {
	t.Parallel()
	changes := alone().changes / 4
	if *lab.Long {
		changes = alone().changes
	}
	p := managed(t)
	p.manager.Fill(p.app.Secret, p.lock, 1, "marks", neighbours()...)
	p.node = p.lab.StartNode("node", nil)
	done := make(chan struct{})
	var asking sync.WaitGroup
	for range asksAtOnce {
		asking.Go(func() { p.watch(t, done) })
	}
	var writing sync.WaitGroup
	for writer := range writers {
		writing.Go(func() { p.write(writer, changes/writers) })
	}
	writing.Wait()
	acknowledged := time.Now()
	newest := p.manager.Newest()
	p.node.WaitBundle(newest)
	t.Logf("%d changes made the bundle %s, and the node had it after %s", changes, newest, time.Since(acknowledged))
	close(done)
	asking.Wait()
	for writer := range writers - 1 {
		if got, err := p.ask(nameOf(writer)); err != nil || got.first != int64(changes/writers) || got.second != got.first {
			t.Errorf("%s ends with %+v %v", nameOf(writer), got, err)
		}
	}
	for _, entry := range neighbours() {
		if got, err := p.ask(entry.Key[0]); err != nil || got.first != int64(entry.Value.(int)) {
			t.Fatalf("nobody changed %s, but it ends with %+v %v", entry.Key[0], got, err)
		}
	}
	if got, err := p.ask("a"); err != nil || got.version != int64(1+changes/writers) || got.stamp != got.version {
		t.Errorf("the last version is %+v %v", got, err)
	}
	p.node.WaitHealth("healthy")
}

func nameOf(writer int) string { return fmt.Sprint("writer-", writer) }

func (p *pair) write(writer, changes int) {
	for change := 1; change <= changes; change++ {
		if writer == writers-1 {
			version := p.manager.Publish(p.app.Secret, p.lock, "One more.", lab.Policy{File: fmt.Sprintf(pairPolicy, change+1), Contract: pairContract}, true)
			p.manager.Switch(p.app.Secret, p.lock, version)
			continue
		}
		entries := []lab.Entry{{Key: []string{nameOf(writer), "first"}, Value: change}, {Key: []string{nameOf(writer), "second"}, Value: change}}
		p.change(entries)
	}
}

func (p *pair) change(entries []lab.Entry) {
	const outdated = "p2pm-000i-409-06"
	call := lab.Call{Method: http.MethodPatch, Path: "/v1/locks/" + p.lock + "/policy/1/data/marks", Credential: p.app.Secret}
	for {
		call.Body = lab.Change{Revision: p.manager.Revision(p.app.Secret, p.lock, 1, "marks"), Put: entries, AllVersions: true}
		if answer := p.manager.Call(call); answer.State != outdated {
			if answer.Status != http.StatusOK {
				panic(string(answer.Body))
			}
			return
		}
	}
}

func (p *pair) watch(t *testing.T, done chan struct{}) {
	before := map[string]shown{}
	asked := 0
	for {
		select {
		case <-done:
			t.Logf("%d answers were right", asked)
			return
		case <-time.After(pauseOfAsking):
		}
		caller := nameOf(asked % (writers - 1))
		got, err := p.ask(caller)
		last := before[caller]
		if err != nil || got.first != got.second || got.stamp != got.version || got.first < last.first || got.version < last.version || got.bundle.Compare(last.bundle) < 0 {
			t.Errorf("%s gets %+v after %+v: %v", caller, got, last, err)
			return
		}
		before[caller], asked = got, asked+1
	}
}

const managerStarts = "p2p-m is starting, and compares its state with the storage."

func TestManagerReadsADamagedRootOnce(t *testing.T) {
	t.Parallel()
	for _, bucket := range []string{lab.Bundles, lab.OwnPart} {
		t.Run(bucket, func(t *testing.T) {
			p := managed(t)
			p.manager.Storage.Set(func(r lab.Request) lab.Act {
				if r.Method != http.MethodGet || !r.Root() || r.Bucket != bucket {
					return lab.Act{}
				}
				return lab.Act{Change: func(reply *lab.Reply) {
					if len(reply.Body) > 0 {
						reply.Body = reply.Body[:len(reply.Body)/2]
					}
				}}
			})
			p.manager.Restart()
			var problems []string
			if !lab.Until(readyLimit, func() bool {
				health, err := p.manager.Health()
				problems = health.Problems
				return err == nil && health.Status == "not_ready" && len(health.Problems) > 0 && !slices.Contains(health.Problems, managerStarts)
			}) {
				t.Error("p2p-m does not see the damage")
			}
			t.Logf("with a damaged root in the answer, p2p-m says %q", problems)
			p.manager.Storage.Open()
			p.manager.WaitHealth("healthy")
			p.manager.NewApp("one-more")
		})
	}
}
