package faults

import (
	"bytes"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	noSavedBundle   = "The node has no saved bundle, and it cannot read a bundle from the storage."
	damagedAndAlone = "The saved bundle is damaged, and the node cannot read a bundle from the storage."
	otherPlace      = "The node refused a bundle, because it belongs to another installation."
	keyRefused      = "The storage refuses the key of the node."
	nothingThere    = "The storage has no bundle at this place."
	unknownForm     = "The node refused a bundle, because this release cannot read it."
	wrongSignature  = "The node refused a bundle, because its signature is wrong."
	notReady        = "not_ready"
	kills           = 8
	pauseOfWatching = 100 * time.Microsecond
	laterEachTime   = 5 * time.Millisecond
	longCaller      = 1000
	mebibyte        = 1 << 20
	memoryForAll    = 1 << 30
)

func (s *stage) needsLittleMemory() {
	s.t.Helper()
	_, highest := s.system.program().Memory()
	s.t.Logf("the node needed %d MiB", highest/mebibyte)
	if highest > memoryForAll {
		s.t.Error("the node needs too much memory")
	}
}

func ended(s *stage, allowed ...class) {
	s.t.Helper()
	s.finish()
	s.mustBeRight(allowed...)
}

func TestFault01NoBundleAnywhere(t *testing.T) {
	t.Parallel()
	s := nodeStage(t, alone())
	s.cut(dropped)
	s.publish(change{})
	s.system.program().Start()
	s.sees(notReady, noSavedBundle)
	end := s.steady()
	time.Sleep(s.phase / 2)
	if counts := s.main.all(); counts[unready] == 0 || countOf(counts, answered, wrong, strange) > 0 {
		t.Errorf("a node without a bundle gives %v", counts)
	}
	end()
	s.connect()
	s.follow(time.Now())
	s.sees(healthy)
	s.steady()
	time.Sleep(s.phase / 2)
	ended(s, unready)
}

func TestFault03OtherOutages(t *testing.T) {
	t.Parallel()
	f := alone()
	f.settings = lab.Settings{"log_level": "debug"}
	s := nodeStage(t, f)
	s.running()
	for _, outage := range []struct {
		act     lab.Act
		problem string
	}{
		{hanging, cannotReach}, {lab.Act{Status: http.StatusInternalServerError}, cannotReach}, {lab.Act{Status: http.StatusTooManyRequests}, cannotReach},
		{lab.Act{Status: http.StatusForbidden}, keyRefused}, {lab.Act{Status: http.StatusNotFound}, nothingThere},
		{lab.Act{Status: http.StatusOK}, cannotReach},
		{lab.Act{Change: func(r *lab.Reply) { r.Body = r.Body[:len(r.Body)/2] }}, unknownForm},
	} {
		s.publish(everything)
		s.cut(outage.act)
		s.publish(everything)
		s.sees(degraded, outage.problem)
		s.connect()
		s.follow(time.Now())
		s.sees(healthy)
	}
	s.cut(hanging)
	s.waitSaved()
	s.stop()
	s.mayGoBackToSaved()
	launched := s.launch()
	t.Logf("with a silent storage, the node answers %s after its start", time.Since(launched))
	s.sees(degraded, cannotReach)
	ended(s, broken)
}

func TestFault04FileArrivesDamagedOnce(t *testing.T) {
	t.Parallel()
	s := nodeStage(t, alone())
	s.running()
	half := func(r *lab.Reply) { r.Body = r.Body[:len(r.Body)/2] }
	oneBit := func(r *lab.Reply) { r.Body = changedAt(r.Body, 0.5) }
	missing := func(r *lab.Reply) { *r = lab.Reply{Status: http.StatusNotFound} }
	for _, damage := range []struct {
		root    bool
		change  func(r *lab.Reply)
		problem string
	}{
		{true, half, unknownForm}, {true, oneBit, wrongSignature},
		{false, half, partIsWrong}, {false, oneBit, partIsWrong}, {false, missing, partIsWrong},
	} {
		s.system.gate().Set(func(r lab.Request) lab.Act {
			if r.Root() != damage.root {
				return s.pass(r)
			}
			return lab.Act{Change: func(r *lab.Reply) {
				if len(r.Body) > 0 {
					damage.change(r)
				}
			}}
		})
		s.publish(everything)
		s.sees(degraded, damage.problem)
		s.system.gate().Set(s.pass)
		s.follow(time.Now())
		s.sees(healthy)
	}
	ended(s)
}

func TestFault05OlderBundleAtTheStart(t *testing.T) {
	t.Parallel()
	s := nodeStage(t, alone())
	n := s.node()
	s.running()
	old := s.newest
	s.follow(s.publish(everything))
	s.waitSaved()
	n.putBack(old)
	s.stop()
	s.mayGoBackToSaved()
	s.launch()
	s.sees(degraded, olderBundle)

	other := s.newest
	other.policy += 100
	root, files := n.build(other, policyOf(other.policy))
	n.upload(files)
	s.lab.Storage.PutRoot(lab.Bundles, n.seal(root, s.lab.SigningKey))
	s.sees(degraded, otherContent)
	s.rest(2)

	root.Installation, root.Number.Count = "installation_other", root.Number.Count+1
	s.lab.Storage.PutRoot(lab.Bundles, n.seal(root, s.lab.SigningKey))
	s.sees(degraded, otherPlace)
	s.rest(2)
	s.follow(s.publish(everything))
	s.sees(healthy)
	ended(s, broken)
}

func TestFault06DamagedInEveryWay(t *testing.T) {
	t.Parallel()
	s := nodeStage(t, alone())
	n := s.node()
	s.running()()
	root := filepath.Join(n.node.DataFolder(), "bundle", "root")
	part := func() string {
		files, _ := filepath.Glob(filepath.Join(n.node.DataFolder(), "bundle", "parts", "*", "*"))
		return files[rand.IntN(len(files))]
	}
	half := func(path string) {
		if info, err := os.Stat(path); err != nil || os.Chmod(path, 0o600) != nil || os.Truncate(path, info.Size()/2) != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"bit in the root", "half a root", "no root", "bit in a file", "half a file", "no file", "empty file"} {
		s.waitSaved()
		s.stop()
		s.mayGoBackTo(versions{})
		switch name {
		case "bit in the root":
			damageFile(t, root)
		case "half a root":
			half(root)
		case "no root":
			os.Remove(root)
		case "bit in a file":
			damageFile(t, part())
		case "half a file":
			half(part())
		case "no file":
			os.Remove(part())
		case "empty file":
			path := part()
			os.Chmod(path, 0o600)
			os.Truncate(path, 0)
		}
		s.cut(dropped)
		s.system.program().Start()
		problem := damagedAndAlone
		if name == "no root" {
			problem = noSavedBundle
		}
		s.sees(notReady, problem)
		if r := s.probe(); r.class != unready {
			t.Errorf("%s: the node without a usable bundle says %s", name, r.text)
		}
		s.connect()
		s.follow(time.Now())
		s.sees(healthy)
	}
	s.steady()
	time.Sleep(s.phase / 2)
	ended(s)
}

func TestFault07MemoryStaysSmall(t *testing.T) {
	t.Parallel()
	s := nodeStage(t, alone())
	s.running()
	s.asideAt(sideRate*10, meanLock, meanCallers...)
	time.Sleep(s.phase)
	s.needsLittleMemory()
	ended(s)
}

func TestFault11LostRecordsAreCounted(t *testing.T) {
	t.Parallel()
	f := alone()
	f.records, f.connections = true, 32
	s := nodeStage(t, f)
	s.publish(change{})
	s.launch()
	s.lab.Receiver.Gate.Set(func(lab.Request) lab.Act { return hanging })
	padding := strings.Repeat("x", longCaller)
	end := s.start(s.loadOf(s.main, 0, func(int64) question { return question{lock: mainLock, caller: padding} }))
	lost := func() float64 {
		health, err := s.node().node.Health()
		if err != nil {
			t.Fatal(err)
		}
		count, _ := health.Metrics["records_lost"].(float64)
		return count
	}
	if !lab.Until(followLimit, func() bool { return lost() > 0 }) {
		t.Fatal("the node loses no record")
	}
	time.Sleep(time.Second)
	end()
	s.lab.Receiver.Gate.Open()
	asked := s.main.decisions()
	for id := range s.probes.decisions() {
		asked[id] = true
	}
	arrived, seen := 0, 0
	for grew := time.Now(); arrived+int(lost()) < len(asked) && time.Since(grew) < readyLimit; time.Sleep(time.Second) {
		if now := bytes.Count(s.lab.Receiver.Text("node"), []byte("\n")); now > arrived {
			arrived, grew = now, time.Now()
		}
	}
	for _, record := range s.lab.Receiver.Records("node") {
		if asked[record["id"].(string)] {
			seen++
		}
	}
	t.Logf("%d answers, %d records, %.0f lost", len(asked), arrived, lost())
	if seen != arrived || arrived+int(lost()) != len(asked) {
		t.Errorf("%d answers, but %d records, %d of them of these answers, and %.0f lost", len(asked), arrived, seen, lost())
	}
	ended(s)
}

func TestFault12RunningQuestionsGetTheirAnswer(t *testing.T) {
	t.Parallel()
	const (
		running  = 4
		turns    = 750000
		midway   = 50 * time.Millisecond
		allSteps = 100000000
	)
	f := alone()
	f.records = true
	f.settings = lab.Settings{"limits": lab.Settings{
		"decision_time": "5s", "decision_steps": allSteps, "decisions_at_once_per_version": running, "decisions_at_once_per_lock": running,
	}}
	s := nodeStage(t, f)
	s.running()()
	answers := make(chan time.Time, running)
	l := s.loadOf(s.side, 0, nil)
	for range running {
		c := newConnection(s.system.program().PublicAddress(), l.roots)
		defer c.close()
		if r := l.one(c, personQuestion(0, s.form.people), time.Now()); r.class != answered {
			t.Fatal(r.text)
		}
		go func() {
			l.one(c, question{lock: slowLock, caller: "slow", turns: turns}, time.Now())
			answers <- time.Now()
		}()
	}
	time.Sleep(midway)
	told := time.Now()
	s.stop()
	for range running {
		if at := <-answers; at.Before(told) {
			t.Error("a slow question ended before the node had to stop, so this run proves nothing")
		}
	}
	if counts := s.side.all(); counts[answered] != 2*running || s.side.again > 0 {
		t.Errorf("a stop during %d questions gives %v, and %d needed a second connection: %v", running, counts, s.side.again, s.side.examples)
	}
	s.everyDecisionHasARecord()
}

func TestFault13KillWhileSaving(t *testing.T) {
	t.Parallel()
	s := nodeStage(t, alone())
	s.publish(change{})
	s.launch()
	s.waitSaved()
	s.steady()
	parts := func() []string {
		files, _ := filepath.Glob(s.node().savedFile("parts/*/*"))
		return files
	}
	interrupted := 0
	for kill := range kills {
		before := parts()
		s.publish(everything)
		isNew := func(file string) bool { return !slices.Contains(before, file) }
		for began := time.Now(); !slices.ContainsFunc(parts(), isNew) && time.Since(began) < readyLimit; {
			time.Sleep(pauseOfWatching)
		}
		time.Sleep(time.Duration(kill) * laterEachTime)
		s.kill()
		s.mayGoBackToSaved()
		if !s.system.savedAll() {
			interrupted++
		}
		s.cut(dropped)
		s.launch()
		s.sees(degraded, cannotReach)
		s.connect()
		s.follow(time.Now())
		s.sees(healthy)
	}
	t.Logf("%d of %d kills came before the end of the save", interrupted, kills)
	if interrupted == 0 {
		t.Error("no kill came during a save, so this run proves nothing")
	}
	ended(s, broken)
}

func TestFault15RefusesAtOnce(t *testing.T) {
	t.Parallel()
	const (
		atOnce    = 16
		usualWait = 50 * time.Millisecond
		busyTimes = 4
	)
	f := alone()
	f.settings = slowIsAllowed
	s := nodeStage(t, f)
	s.running()
	var mutex sync.Mutex
	var waits []time.Duration
	l := s.loadOf(s.side, 0, nil)
	var group sync.WaitGroup
	for began := time.Now(); len(waits) < atOnce*busyTimes && time.Since(began) < followLimit; {
		for range atOnce {
			group.Go(func() {
				c := newConnection(s.system.program().PublicAddress(), l.roots)
				defer c.close()
				l.one(c, personQuestion(0, s.form.people), time.Now())
				asked := time.Now()
				if r := l.one(c, question{lock: slowLock, caller: "slow", turns: 10 * slowTurns}, asked); r.class == busy {
					mutex.Lock()
					defer mutex.Unlock()
					waits = append(waits, time.Since(asked))
				}
			})
		}
		group.Wait()
	}
	if len(waits) < atOnce*busyTimes {
		t.Fatalf("too many slow questions give %v", s.side.all())
	}
	slices.Sort(waits)
	middle := waits[len(waits)/2]
	t.Logf("%d refusals, the middle one after %s. All answers: %v", len(waits), middle, s.side.all())
	if middle < usualWait || middle > busyTimes*usualWait {
		t.Errorf("a refusal takes %s, wanted about %s", middle, usualWait)
	}
	if refusals := s.main.all()[busy]; refusals > 0 {
		t.Errorf("too many questions to one lock refuse %d questions to another", refusals)
	}
	ended(s)
}

func TestWrongClock(t *testing.T) {
	t.Parallel()
	s := nodeStage(t, alone())
	n := s.node()
	for _, savedAt := range []time.Time{time.Unix(0, 0), time.Now().AddDate(50, 0, 0)} {
		g := s.next(everything)
		root, files := n.build(g, policyOf(g.policy))
		root.SavedAt = savedAt.UTC().Truncate(time.Second)
		n.upload(files)
		s.history.add(g)
		s.lab.Storage.PutRoot(lab.Bundles, n.seal(root, s.lab.SigningKey))
		if g.number == 1 {
			s.launch()
			s.steady()
		}
		s.follow(time.Now())
		s.sees(healthy)
	}
	s.follow(s.publish(everything))
	ended(s)
}
