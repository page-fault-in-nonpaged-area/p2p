package faults

import (
	"flag"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

var (
	opaPath   = flag.String("opa", "", "the program OPA v1.23.3. With it, the comparison runs. It needs the whole machine")
	noOneElse = flag.Bool("alone", false, "nothing else runs on the machine. The tests then also judge times, and refusals of a busy node")
)

func alone() form {
	return form{
		poll: 1, phase: 6 * time.Second, outage: 15 * time.Second, rate: 300, connections: 64, limit: 5 * time.Second,
		people: 5000, changes: 1000, changeEvery: 40 * time.Millisecond,
	}
}

func nodeSettings(f form) lab.Settings {
	settings := lab.Settings{"poll_interval": fmt.Sprint(f.poll, "s"), "log_level": "info"}
	for name, value := range f.settings {
		settings[name] = value
	}
	return settings
}

func nodeStage(t testing.TB, f form) *stage {
	t.Helper()
	return newStage(t, f, func(l *lab.Lab, h *history) system { return newNodeSystem(t, l, h, f.people, nodeSettings(f)) })
}

func faultAlone(t *testing.T, number int, f form, allowed ...class) *stage {
	t.Helper()
	t.Parallel()
	at := slices.IndexFunc(faults, func(f fault) bool { return f.number == number })
	s := nodeStage(t, f)
	faults[at].run(s)
	s.finish()
	s.mustBeRight(allowed...)
	return s
}

var slowIsAllowed = lab.Settings{"limits": lab.Settings{"decision_time": "5s", "decision_steps": 10000000}}

func (s *stage) everyDecisionHasARecord() {
	s.t.Helper()
	missing := map[string]bool{}
	if !lab.Until(readyLimit, func() bool {
		missing = map[string]bool{}
		for _, t := range []*tally{s.main, s.side, s.probes} {
			for id := range t.decisions() {
				missing[id] = true
			}
		}
		for _, record := range s.lab.Receiver.Records("node") {
			delete(missing, record["id"].(string))
		}
		return len(missing) == 0
	}) {
		s.t.Errorf("%d decisions have no record", len(missing))
	}
}

func TestFault01StartWithoutSavedBundle(t *testing.T) { faultAlone(t, 1, alone()) }

func TestFault02RestartWithoutStorage(t *testing.T) { faultAlone(t, 2, alone()) }

func TestFault03Outage(t *testing.T) { faultAlone(t, 3, alone()) }

func TestFault04WrongBundles(t *testing.T) { faultAlone(t, 4, alone()) }

func TestFault05OlderBundle(t *testing.T) { faultAlone(t, 5, alone()) }

func TestFault06DamagedSavedBundle(t *testing.T) { faultAlone(t, 6, alone()) }

func TestFault07MeanPolicies(t *testing.T) {
	s := faultAlone(t, 7, alone())
	for caller, reason := range map[string]string{
		"loop": tooMuchWork, "number": tooMuchWork, "text": tooMuchMemory, "list": tooMuchMemory, "shift": tooMuchMemory, "wide": tooMuchMemory,
	} {
		s.isStopped(question{lock: meanLock, caller: caller}, reason)
	}
}

func TestFault07TooMuchTime(t *testing.T) {
	t.Parallel()
	const allSteps = 100000000
	f := alone()
	f.settings = lab.Settings{"limits": lab.Settings{"decision_steps": allSteps}}
	s := nodeStage(t, f)
	s.running()
	s.isStopped(question{lock: meanLock, caller: "loop"}, tooMuchTime)
	ended(s)
}

const (
	tooMuchTime   = "used too much time"
	tooMuchWork   = "used too much work"
	tooMuchMemory = "used too much memory"
)

func (s *stage) isStopped(mean question, reason string) {
	s.t.Helper()
	l, r := s.loadOf(s.side, 0, nil), reply{}
	if !lab.Until(time.Second, func() bool {
		r = l.one(s.probing, mean, time.Now())
		return r.class == limited && strings.Contains(r.text, reason)
	}) {
		s.t.Errorf("the mean policy %s gives %s, wanted that it %s", mean.caller, r.text, reason)
	}
}

func TestFault08ChangesDuringSlowPolicy(t *testing.T) {
	f := alone()
	f.settings = slowIsAllowed
	s := faultAlone(t, 8, f)
	t.Logf("%d answers of the slow policy came after the node had a newer bundle", s.side.passed)
	if s.side.passed == 0 {
		t.Error("no change arrived while the slow policy ran, so this run proves nothing")
	}
}

func TestFault09ManyChanges(t *testing.T) { faultAlone(t, 9, alone()) }

func TestFault10LargeReplacement(t *testing.T) {
	f := alone()
	f.people = 100000
	if *lab.Long {
		f.people = 1000000
	}
	faultAlone(t, 10, f)
}

func TestFault11SilentReceiver(t *testing.T) {
	f := alone()
	f.records = true
	faultAlone(t, 11, f).everyDecisionHasARecord()
}

func TestFault12StopWhileBusy(t *testing.T) {
	f := alone()
	f.records, f.settings = true, slowIsAllowed
	faultAlone(t, 12, f, broken).everyDecisionHasARecord()
}

func TestFault13KillAndRestart(t *testing.T) { faultAlone(t, 13, alone(), broken) }

func TestFault14HostileQuestions(t *testing.T) { faultAlone(t, 14, alone()).needsLittleMemory() }

func TestFault15TooManyQuestions(t *testing.T) {
	f := alone()
	f.processors, f.connections, f.limit = 1, 256, time.Second
	faultAlone(t, 15, f, busy, late, unsent)
}
