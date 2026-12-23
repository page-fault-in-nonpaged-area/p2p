package faults

import (
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	endlessRate   = 100
	answerLimit   = 200 * time.Millisecond
	sharedMistake = 10 * time.Second
	shortMistake  = time.Minute
	longMistake   = 10 * time.Minute
	capacityTime  = 5 * time.Second
	heating       = 40 * time.Second

	capacityConnections = 128
	shareOfRate         = 0.5
)

func (s *stage) capacity() float64 {
	full := newTally()
	full.ids = nil
	l := s.loadOf(full, 0, s.people())
	l.connections, l.limit = capacityConnections, readyLimit
	end := s.start(l)
	time.Sleep(capacityTime / 5)
	if *noOneElse || *opaPath != "" {
		time.Sleep(heating)
	}
	before, began := full.all()[answered], time.Now()
	time.Sleep(capacityTime)
	rate := float64(full.all()[answered]-before) / time.Since(began).Seconds()
	end()
	s.t.Logf("%s can answer %.0f questions each second", s.system.program().Name, rate)
	return rate
}

func (s *stage) prepareAhead() (next func() func(), stop func()) {
	const ahead = 10
	queue, done := make(chan chan func(), ahead), make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		for {
			made, g := make(chan func(), 1), s.next(change{roles: true})
			select {
			case queue <- made:
				group.Go(func() { made <- s.system.prepare(g) })
			case <-done:
				return
			}
		}
	})
	return func() func() { return <-<-queue }, func() { close(done); group.Wait() }
}

func ownWork() time.Duration {
	var used syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &used)
	return time.Duration(used.Utime.Nano() + used.Stime.Nano())
}

func TestMistakeOfOneTeam(t *testing.T) {
	f := alone()
	f.connections, f.people, f.limit, f.poll = 128, 100000, time.Second, 5
	s := nodeStage(t, f)
	s.publish(change{})
	s.launch()
	s.follow(time.Now())
	if s.rate = *givenRate; s.rate == 0 {
		s.rate = shareOfRate * s.capacity()
	}
	next, stopPreparing := s.prepareAhead()
	defer stopPreparing()
	newest := next()
	lasts, allowed := shortMistake, []class{}
	switch {
	case *lab.Long:
		lasts = longMistake
	case !*noOneElse:
		lasts, allowed = sharedMistake, []class{late, unsent}
	}
	workOfNode, workOfTest := s.system.program().Work(), ownWork()
	seen := s.main.versions()
	end := s.steady()
	endAside := s.asideAt(endlessRate, meanLock, "loop")
	each := time.NewTicker(time.Second)
	defer each.Stop()
	replaced := 0
	for began := time.Now(); time.Since(began) < lasts; replaced++ {
		<-each.C
		newest()
		newest = next()
	}
	end()
	endAside()
	t.Logf("in %s, the node worked for %s, and the test itself for %s", lasts, s.system.program().Work()-workOfNode, ownWork()-workOfTest)
	s.finish()
	s.mustBeRight(allowed...)
	side := s.side.all()
	t.Logf("%d data sets in %s, %.0f questions each second. The endless policy: %v", replaced, lasts, s.rate, side)
	t.Logf("99.9%% of the answers came within %s, and 99.99%% within %s", s.main.within(0.999), s.main.within(0.9999))
	if *noOneElse && s.main.longest > answerLimit {
		t.Errorf("the longest answer took %s", s.main.longest)
	}
	const leastShare = 0.7
	enough := func(count int64, wanted float64) bool { return float64(count) >= leastShare*wanted }
	if side[answered] > 0 || !enough(side[limited], endlessRate*lasts.Seconds()) {
		t.Errorf("the endless policy gives %v", side)
	}
	if !enough(int64(replaced), lasts.Seconds()) {
		t.Errorf("only %d data sets in %s, wanted one each second", replaced, lasts)
	}
	if looks := lasts.Seconds() / float64(s.poll); !enough(int64(s.main.versions()-seen), looks-1) {
		t.Errorf("the answers come from only %d new data sets", s.main.versions()-seen)
	}
}
