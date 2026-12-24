package faults

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	podWriters    = 12
	shortChaos    = 60 * time.Second
	longChaos     = 10 * time.Minute
	leastFreeze   = 5 * time.Second
	mostFreeze    = 25 * time.Second
	mostDead      = 3 * time.Second
	stepOfChaos   = 200 * time.Millisecond
	podCallLimit  = 3 * time.Second
	waitsForPUT   = 3 * time.Second
	lateAfterKill = 5 * time.Second
	beforeItLives = 4 * time.Second
	lateTries     = 2
	looksAgain    = 1500 * time.Millisecond
	everythingIn  = 10 * time.Second
	pauseOfWriter = 20 * time.Millisecond
)

type pod struct {
	*lab.Manager
	back   time.Time
	frozen bool
	roots  chan sentRoot

	mutex sync.Mutex
	holds bool
}

type sentRoot struct {
	by   *pod
	file []byte
}

type lateRoot struct {
	at           time.Time
	before, file []byte
}

func (p *pod) isBusy() bool { return !p.back.IsZero() }

func (p *pod) atStorage(r lab.Request) lab.Act {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if r.Method != http.MethodPut || !r.Root() || !p.holds {
		return lab.Act{}
	}
	select {
	case p.roots <- sentRoot{p, r.Body}:
	default:
	}
	return lab.Act{Wait: mostFreeze, Drop: true}
}

func (p *pod) hold(holds bool) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.holds = holds
}

type chaos struct {
	storage *lab.Storage
	seen    atomic.Pointer[[]byte]
	pods    []*pod
	roots   chan sentRoot
	late    []lateRoot
	kills   int
	freezes int
	older   int
}

func (c *chaos) run(length time.Duration) {
	c.next(true, true)
	for end := time.Now().Add(length); time.Now().Before(end); time.Sleep(stepOfChaos) {
		c.bringLateRoots(time.Now())
		c.bringBack(time.Now())
		if c.living() > 1 {
			c.next(rand.IntN(3) > 0, rand.IntN(2) == 0)
		}
	}
	c.bringLateRoots(time.Now().Add(mostFreeze))
	c.bringBack(time.Now().Add(mostFreeze))
}

func (c *chaos) next(whileItSends, freeze bool) {
	victim, length := c.pods[rand.IntN(len(c.pods))], leastFreeze+rand.N(mostFreeze-leastFreeze)
	if len(c.late) == 0 && c.older == 0 {
		length = mostFreeze
	}
	if whileItSends {
		sent, found := c.waitForRoot()
		if !found {
			return
		}
		victim = sent.by
		late := time.Now().Add(lateAfterKill)
		if freeze {
			late = time.Now().Add(length - beforeItLives)
		}
		c.late = append(c.late, lateRoot{late, c.storage.Root(lab.Bundles), sent.file})
	}
	switch {
	case victim.isBusy():
	case freeze:
		c.freeze(victim, length)
	default:
		c.kill(victim)
	}
}

func (c *chaos) waitForRoot() (sentRoot, bool) {
	select {
	case <-c.roots:
	default:
	}
	for _, p := range c.pods {
		p.hold(true)
		defer p.hold(false)
	}
	select {
	case sent := <-c.roots:
		return sent, true
	case <-time.After(waitsForPUT):
		return sentRoot{}, false
	}
}

func (c *chaos) bringLateRoots(until time.Time) {
	c.late = slices.DeleteFunc(c.late, func(late lateRoot) bool {
		if late.at.After(until) {
			return false
		}
		now := c.storage.Root(lab.Bundles)
		if c.nodeSees(late.file) && !bytes.Equal(now, late.before) && !bytes.Equal(now, late.file) {
			c.older++
		}
		return true
	})
}

func (c *chaos) nodeSees(root []byte) bool {
	for range lateTries {
		c.storage.PutRoot(lab.Bundles, root)
		if lab.Until(looksAgain, func() bool { seen := c.seen.Load(); return seen != nil && bytes.Equal(*seen, root) }) {
			return true
		}
	}
	return false
}

func (c *chaos) atNode(r lab.Request) lab.Act {
	return lab.Act{Change: func(reply *lab.Reply) {
		if r.Root() && reply.Status == http.StatusOK {
			c.seen.Store(&reply.Body)
		}
	}}
}

func (c *chaos) living() int {
	count := 0
	for _, p := range c.pods {
		if !p.isBusy() {
			count++
		}
	}
	return count
}

func (c *chaos) bringBack(until time.Time) {
	for _, p := range c.pods {
		if !p.isBusy() || p.back.After(until) {
			continue
		}
		if p.frozen {
			p.Continue()
		} else {
			p.Launch()
		}
		p.back, p.frozen = time.Time{}, false
	}
}

func (c *chaos) kill(p *pod) {
	p.Kill()
	p.back = time.Now().Add(rand.N(mostDead))
	c.kills++
}

func (c *chaos) freeze(p *pod, length time.Duration) {
	p.Pause()
	p.back, p.frozen = time.Now().Add(length), true
	c.freezes++
}

type podWriter struct {
	name                    string
	acknowledged, attempted int
	saved                   int
}

func (w *podWriter) write(p *pair, pods []*pod, done chan struct{}) {
	for number := 0; ; number++ {
		select {
		case <-done:
			return
		case <-time.After(pauseOfWriter):
		}
		at := pods[(number+rand.IntN(len(pods)))%len(pods)]
		revision, read := p.revisionFrom(at)
		if !read {
			continue
		}
		w.attempted = w.acknowledged + 1
		answer, err := p.lab.Try(at.URL, lab.Call{
			Method: http.MethodPatch, Path: p.marks(), Credential: p.app.Secret, Limit: podCallLimit,
			Body: lab.Change{Revision: revision, Put: []lab.Entry{
				{Key: []string{w.name, "first"}, Value: w.attempted}, {Key: []string{w.name, "second"}, Value: w.attempted},
			}},
		})
		if err == nil && answer.Status == http.StatusOK {
			w.acknowledged = w.attempted
			w.saved++
		}
	}
}

func (p *pair) marks() string { return "/v1/locks/" + p.lock + "/policy/1/data/marks" }

func (p *pair) revisionFrom(at *pod) (string, bool) {
	answer, err := p.lab.Try(at.URL, lab.Call{
		Method: http.MethodGet, Path: p.marks(), Credential: p.app.Secret, Query: url.Values{"key": {"-"}}, Limit: podCallLimit,
	})
	return answer.Text("revision"), err == nil && answer.Status == http.StatusOK
}

func TestThreeManagersWhileTheyDie(t *testing.T) {
	t.Parallel()
	length := shortChaos
	if *lab.Long {
		length = longChaos
	}
	p := managed(t)
	c := &chaos{storage: p.lab.Storage, roots: make(chan sentRoot, 1)}
	for _, m := range []*lab.Manager{p.manager, p.manager.Another("second", nil), p.manager.Another("third", nil)} {
		one := &pod{Manager: m, roots: c.roots}
		m.Storage.Set(one.atStorage)
		if !m.Running() {
			m.Start()
		}
		c.pods = append(c.pods, one)
	}
	p.node = p.lab.StartNode("node", nil)
	p.node.Storage.Set(c.atNode)
	p.node.WaitBundle(p.manager.Release())

	noMoreChanges, noMoreQuestions := make(chan struct{}), make(chan struct{})
	var writing, asking sync.WaitGroup
	all := make([]*podWriter, podWriters)
	for i := range all {
		all[i] = &podWriter{name: nameOf(i)}
		writing.Go(func() { all[i].write(p, c.pods, noMoreChanges) })
	}
	for range asksAtOnce {
		asking.Go(func() { p.watch(t, noMoreQuestions, podWriters) })
	}
	c.run(length)
	close(noMoreChanges)
	writing.Wait()

	ended := time.Now()
	var got []shown
	arrived := lab.Until(everythingIn, func() bool { got = p.valuesOf(all); return p.isEverything(all, got) })
	t.Logf("%d kills and %d freezes. The node saw an older root after a newer one %d times. The node had everything after %s", c.kills, c.freezes, c.older, time.Since(ended))
	if !arrived {
		t.Errorf("%s after the end, the node does not have what the database has: %+v", everythingIn, got)
	}
	if c.older == 0 {
		t.Error("the node saw no older root after a newer one, so this does not prove that a node never goes back")
	}
	close(noMoreQuestions)
	asking.Wait()
	saved := 0
	for i, w := range all {
		if value := int(got[i].first); value < w.acknowledged || value > w.attempted {
			t.Errorf("%s ends with %d. The last change with a 200 was %d, and the last try was %d", w.name, value, w.acknowledged, w.attempted)
		}
		saved += w.saved
	}
	t.Logf("%d changes got a 200", saved)
	if saved < podWriters {
		t.Errorf("only %d changes were saved, so this proves nothing", saved)
	}
	for _, one := range c.pods {
		one.WaitHealth("healthy")
	}
	p.node.WaitHealth("healthy")
	p.checkLog(t, c.pods, saved)
	p.checkNode(t)
}

func (p *pair) valuesOf(all []*podWriter) []shown {
	got := make([]shown, len(all))
	for i, w := range all {
		got[i], _ = p.ask(w.name)
	}
	return got
}

func (p *pair) isEverything(all []*podWriter, got []shown) bool {
	saved := map[string]string{}
	for _, row := range p.manager.State.Rows(`SELECT key[1] || ' ' || value::text FROM policy_data_entries WHERE key[2] = 'first'`) {
		name, value, _ := strings.Cut(row, " ")
		saved[name] = value
	}
	for i, w := range all {
		if saved[w.name] != "" && fmt.Sprint(got[i].first) != saved[w.name] {
			return false
		}
	}
	return len(saved) > 0 && got[0].bundle.String() == p.manager.Newest()
}

func (p *pair) checkLog(t *testing.T, pods []*pod, saved int) {
	lines := map[string]map[string]bool{}
	read := func() int {
		for _, one := range pods {
			for _, record := range p.lab.Receiver.Records(one.Name) {
				if record["kind"] != "data_changed" {
					continue
				}
				id, _ := record["id"].(string)
				line, _ := json.Marshal(record)
				if lines[id] == nil {
					lines[id] = map[string]bool{}
				}
				lines[id][string(line)] = true
			}
		}
		return len(lines)
	}
	if !lab.Until(everythingIn, func() bool { return read() >= saved }) {
		t.Errorf("%d changes got a 200, and the log of changes has only %d", saved, len(lines))
	}
	for id, texts := range lines {
		if len(texts) != 1 {
			t.Errorf("the change %s has %d different records", id, len(texts))
		}
	}
}

func (p *pair) checkNode(t *testing.T) {
	for line := range strings.Lines(p.node.Log()) {
		if strings.Contains(line, "refused a bundle") && !strings.Contains(line, "older") {
			t.Errorf("the node got a wrong bundle: %s", line)
		}
	}
}
