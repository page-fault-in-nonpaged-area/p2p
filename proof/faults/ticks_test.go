package faults

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

func TestTimeBetweenTwoLooks(t *testing.T) {
	t.Parallel()
	const looks = 5
	f := alone()
	f.poll = 5
	s := nodeStage(t, f)
	s.publish(change{})
	s.launch()
	var mutex sync.Mutex
	var at []time.Time
	s.system.gate().Set(func(r lab.Request) lab.Act {
		if s.system.isLook(r) {
			mutex.Lock()
			defer mutex.Unlock()
			at = append(at, time.Now())
		}
		return lab.Act{}
	})
	time.Sleep((looks + 1) * 5 * time.Second)
	mutex.Lock()
	defer mutex.Unlock()
	var between []time.Duration
	for i := range at[1:] {
		between = append(between, at[i+1].Sub(at[i]).Round(10*time.Millisecond))
	}
	t.Logf("with poll_interval 5s, the node looks after %v", between)
	if len(between) == 0 || slices.Max(between) > 7*time.Second || slices.Min(between) < 4*time.Second {
		t.Error("the node does not look every 5 to 6 seconds")
	}
}
