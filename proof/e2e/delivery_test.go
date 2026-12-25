package e2e

import (
	"bytes"
	"crypto/rand"
	"flag"
	"fmt"
	"math"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	mostNodesLimit = 10 * time.Second
	allNodesLimit  = 30 * time.Second
	mostNodes      = 0.99
	askPause       = 100 * time.Millisecond
	mebibyte       = 1 << 20
	otherLoad      = 100
	loadEach       = 3 * time.Second
	loadEntry      = 1000
	leftForOthers  = 1500 * mebibyte
	shareOfShared  = 0.1
	shareIfAlone   = 0.9
	fewNodes       = 5
)

var (
	alone     = flag.Bool("alone", false, "nothing else runs on this machine, so TestDeliveryToManyNodes may use nearly all of it")
	manyNodes = flag.Int("nodes", 20, "how many nodes TestDeliveryToManyNodes starts")
)

func TestDeliveryToAFewNodes(t *testing.T) {
	t.Parallel()
	deliver(t, delivery{nodes: fewNodes, entries: 2000, rounds: 1, small: true, replace: true})
}

func TestDeliveryToManyNodes(t *testing.T) {
	if !*lab.Long {
		t.Skip("this test needs -long")
	}
	for _, load := range []bool{false, true} {
		for _, replace := range []bool{false, true} {
			name := map[bool]string{false: "small changes", true: "replacement"}[replace] + map[bool]string{false: " alone", true: " while another app writes"}[load]
			t.Run(name, func(t *testing.T) {
				deliver(t, delivery{nodes: *manyNodes, entries: 100000, rounds: 3, load: load, small: !replace, replace: replace})
			})
		}
	}
}

type delivery struct {
	nodes, entries, rounds int
	load, small, replace   bool

	t     *testing.T
	lab   *lab.Lab
	all   []*lab.Node
	owner lab.App
	lock  string
	round int
}

func deliver(t *testing.T, d delivery) {
	l := lab.New(t)
	m := l.StartManager(lab.Settings{"log_level": "info"})
	d.t, d.lab, d.owner = t, l, m.NewApp("owner")
	d.lock = m.NewLock(d.owner.Secret, "Bills")
	m.Publish(d.owner.Secret, d.lock, "Admins.", admins, false)
	m.Fill(d.owner.Secret, d.lock, 1, "roles", d.people(0)...)
	m.Switch(d.owner.Secret, d.lock, 1)
	stop := func() {}
	if d.load {
		stop = startLoad(t, l, m)
	}
	l.Processors = 1
	d.start(m)

	for range d.rounds {
		work := d.oneRound(m)
		t.Logf("in this round, each node worked %.1f s", work.Seconds())
	}
	stop()
	highest := int64(0)
	for _, n := range d.all {
		_, most := n.Memory()
		highest = max(highest, most)
	}
	t.Logf("the largest node needed %d MiB", highest/mebibyte)
	if len(d.all) < d.nodes {
		t.Skipf("this proves nothing for %[2]d nodes: only %[1]d ran", len(d.all), d.nodes)
	}
}

func (d *delivery) oneRound(m *lab.Manager) (workOfEachNode time.Duration) {
	d.t.Helper()
	before := d.work()
	if d.small {
		d.changeALittle(m)
	}
	if d.replace {
		d.round++
		m.Fill(d.owner.Secret, d.lock, 1, "roles", d.people(d.round)...)
		d.follow("the replacement of the data set", time.Now(), 1, "1", fmt.Sprint(d.round%2 == 0))
	}
	return (d.work() - before) / time.Duration(len(d.all))
}

func (d *delivery) changeALittle(m *lab.Manager) {
	d.t.Helper()
	const removed = "0"
	key := [][]string{{"acme", removed}}
	version := m.Publish(d.owner.Secret, d.lock, "Helpers.", helpers, true)
	d.follow("a new version", time.Now(), version, "2", "true")
	m.Switch(d.owner.Secret, d.lock, version)
	d.follow("a switch of the current version", time.Now(), "current", "2", "true")
	m.Switch(d.owner.Secret, d.lock, 1)
	m.Must("000g-200-01", lab.Call{Method: http.MethodDelete, Path: fmt.Sprintf("/v1/locks/%s/policy/%d", d.lock, version), Credential: d.owner.Secret})

	m.Change(d.owner.Secret, d.lock, 1, "roles", lab.Change{Put: []lab.Entry{role(removed, "admin")}})
	d.follow("the addition of one entry", time.Now(), 1, removed, "true")
	revision, asked := m.Revision(d.owner.Secret, d.lock, 1, "roles"), time.Now()
	m.Change(d.owner.Secret, d.lock, 1, "roles", lab.Change{Revision: revision, Remove: key})
	d.follow("the removal of one entry", asked, 1, removed, "false")
}

func (d *delivery) work() time.Duration {
	sum := time.Duration(0)
	for _, n := range d.all {
		sum += n.Work()
	}
	return sum
}

func (d *delivery) people(round int) []lab.Entry {
	odd, even := "admin", "helper"
	if round%2 == 1 {
		odd, even = even, odd
	}
	entries := make([]lab.Entry, d.entries)
	for i := range entries {
		entries[i] = role(fmt.Sprint(i+1), even, fmt.Sprint("round ", round))
		if (i+1)%2 == 1 {
			entries[i] = role(fmt.Sprint(i+1), odd, fmt.Sprint("round ", round))
		}
	}
	return entries
}

func (d *delivery) start(m *lab.Manager) {
	d.t.Helper()
	settings := lab.Settings{"poll_interval": nil, "start_wait": nil, "log_level": "info", "bundle": d.lab.Storage.WithoutGate()}
	first := d.lab.NewNode("node-0", settings)
	first.Start()
	first.WaitHealth("healthy")
	d.all = []*lab.Node{first}
	nodes := d.fits(m)
	for i := 1; i < nodes; i++ {
		n := d.lab.NewNode(fmt.Sprint("node-", i), settings)
		n.Launch()
		d.all = append(d.all, n)
		time.Sleep(5 * time.Second / time.Duration(nodes))
	}
	for _, n := range d.all {
		n.WaitBundle(m.Newest())
	}
}

func (d *delivery) fits(m *lab.Manager) int {
	d.t.Helper()
	if d.nodes <= fewNodes {
		return fewNodes
	}
	work := d.oneRound(m)
	_, highest := d.all[0].Memory()
	memory := highest - d.all[0].Shared()
	share := shareOfShared
	if *alone {
		share = shareIfAlone
	}
	processors := float64(runtime.NumCPU()) * share
	fits := min(int((lab.FreeMemory()-leftForOthers)/memory), int(processors*(mostNodesLimit/2).Seconds()/work.Seconds()))
	if fits < d.nodes {
		d.t.Logf("%d nodes are wanted, and this machine holds only %d. For one round, a node needs %d MiB, and %.2f s of work", d.nodes, fits, memory/mebibyte, work.Seconds())
		return fits
	}
	return d.nodes
}

func (d *delivery) follow(change string, since time.Time, version any, user, output string) {
	d.t.Helper()
	times := make([]time.Duration, len(d.all))
	var group sync.WaitGroup
	for i, n := range d.all {
		group.Go(func() {
			call := lab.Call{Method: http.MethodPost, Path: "/v1/decisions", Credential: d.owner.Pass, Body: ask(d.lock, version, user)}
			for times[i] = math.MaxInt64; time.Since(since) < 2*allNodesLimit; time.Sleep(askPause) {
				if answer, err := d.lab.Try(n.URL, call); err == nil && answer.Output() == output {
					times[i] = time.Since(since)
					return
				}
			}
		})
	}
	group.Wait()
	slices.Sort(times)
	most := times[int(math.Ceil(mostNodes*float64(len(times))))-1]
	last := times[len(times)-1]
	d.t.Logf("%s: half of %d nodes after %.1f s, 99%% after %.1f s, all after %.1f s", change, len(times),
		times[len(times)/2].Seconds(), most.Seconds(), last.Seconds())
	if most > mostNodesLimit || last > allNodesLimit {
		d.t.Errorf("%s reaches the nodes too late", change)
	}
}

func startLoad(t *testing.T, l *lab.Lab, m *lab.Manager) (stop func()) {
	t.Helper()
	var written atomic.Int64
	m.Storage.Set(func(r lab.Request) lab.Act {
		if r.Method == http.MethodPut && r.Bucket == lab.Bundles {
			written.Add(int64(len(r.Body)))
		}
		return lab.Act{}
	})
	app := m.NewApp("writer")
	lock := m.NewLock(app.Secret, "Much data")
	m.Publish(app.Secret, lock, "Much data.", admins, false)
	entries := make([]lab.Entry, int(1.2*otherLoad*mebibyte*loadEach.Minutes())/loadEntry)
	write := func() {
		for i := range entries {
			entries[i] = lab.Entry{Key: []string{"acme", fmt.Sprint(i)}, Value: []string{randomText(loadEntry)}}
		}
		m.Fill(app.Secret, lock, 1, "roles", entries...)
	}
	write()
	done := make(chan struct{})
	var group sync.WaitGroup
	began := time.Now()
	written.Store(0)
	group.Go(func() {
		ticker := time.NewTicker(loadEach)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				write()
			}
		}
	})
	return func() {
		rate := float64(written.Load()) / mebibyte / time.Since(began).Minutes()
		close(done)
		group.Wait()
		t.Logf("p2p-m wrote %.0f MiB in each minute into the storage", rate)
		if rate < otherLoad {
			t.Errorf("the other app has to write %d MiB in each minute, so this run proves nothing", otherLoad)
		}
	}
}

func randomText(size int) string {
	var text bytes.Buffer
	for text.Len() < size {
		text.WriteString(rand.Text())
	}
	return strings.ToLower(text.String()[:size])
}
