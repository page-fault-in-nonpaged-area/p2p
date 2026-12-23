package faults

import (
	"flag"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

var cutOff = flag.Duration("cut-off", 2*time.Minute, "how long the node of SC-006 cannot reach the storage. The full time is 24h")

const (
	upToDateLimit  = 30 * time.Second
	restartsWithin = 2
)

func TestCutOff(t *testing.T) {
	t.Parallel()
	f := alone()
	f.poll = 5
	f.settings = lab.Settings{"start_wait": nil}
	s := nodeStage(t, f)
	end := s.running()
	began, before := time.Now(), s.probes.now()
	s.cut(dropped)
	publish := s.system.prepare(s.next(everything))
	publish()
	for restart := range restartsWithin {
		time.Sleep(*cutOff / (restartsWithin + 1))
		if restart == 0 {
			end()
			s.stop()
		} else {
			s.kill()
		}
		s.mayGoBackToSaved()
		launched := s.launch()
		t.Logf("the cut off node answers %s after its start", time.Since(launched))
		s.sees(degraded, cannotReach)
		if restart == 0 {
			s.steady()
		}
	}
	time.Sleep(time.Until(began.Add(*cutOff)))
	if after := s.main.now(); after != before || s.probes.now() != before {
		t.Errorf("the cut off node had %+v before, and has %+v", before, after)
	}
	s.connect()
	if took := s.follow(time.Now()); took > upToDateLimit {
		t.Errorf("the node is up to date only after %s", took)
	}
	s.sees(healthy)
	ended(s, broken)
}
