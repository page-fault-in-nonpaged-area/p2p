package faults

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

var everything = change{policy: true, roles: true}

const (
	cannotReach  = "The node cannot reach the storage."
	partIsWrong  = "The node refused a bundle, because a part of it is missing or damaged."
	olderBundle  = "The node refused a bundle, because it is older than its own."
	otherContent = "The node refused a bundle, because it has the number of its own bundle, but other content."
	onePolicy    = "The node cannot load one (1) policy."
	healthy      = "healthy"
	degraded     = "degraded"
	hangsForEver = time.Hour
	attackPause  = 50 * time.Millisecond
	overload     = 2
	slowChanges  = 10
	largeChanges = 2

	phasesWithRestart = 3
)

var (
	dropped = lab.Act{Drop: true}
	hanging = lab.Act{Wait: hangsForEver, Drop: true}
)

func (s *stage) running() (end func()) {
	s.t.Helper()
	s.publish(change{})
	s.launch()
	s.follow(time.Now())
	s.follows = nil
	s.waitSaved()
	return s.steady()
}

func startWithoutSavedBundle(s *stage) {
	s.publish(change{})
	s.publish(everything)
	s.follow(s.launch())
	s.sees(healthy)
	s.steady()
	time.Sleep(s.phase)
}

func restartWithoutStorage(s *stage) {
	end := s.running()
	time.Sleep(s.phase / 2)
	end()
	s.cut(dropped)
	s.stop()
	publish := s.system.prepare(s.next(everything))
	s.launch()
	s.sees(degraded, cannotReach)
	s.steady()
	publish()
	time.Sleep(s.phase / 2)
	s.afterALook()
	s.connect()
	s.follow(time.Now())
	s.sees(healthy)
	time.Sleep(s.phase / 2)
}

func longOutage(s *stage) {
	s.running()
	s.cut(dropped)
	s.sees(degraded, cannotReach)
	s.publish(everything)
	time.Sleep(s.outage)
	s.afterALook()
	s.connect()
	s.follow(time.Now())
	s.sees(healthy)
	time.Sleep(s.phase / 2)
}

func wrongBundles(s *stage) {
	s.running()
	good := s.newest
	unused := s.next(change{policy: true})
	s.newest.policy = good.policy
	for _, harm := range s.system.harms(unused) {
		harm.do()
		s.waitRequestFor(harm.object)
		if harm.problem != "" {
			s.sees(degraded, harm.problem)
		}
		s.rest(0.5)
	}
	s.system.publishWithoutSecondPolicy(s.next(change{}))
	s.sees(degraded, onePolicy)
	s.aside(secondLock)
	s.afterALook()
	s.rest(0.5)
	if s.node() != nil && s.side.all()[refused] == 0 {
		s.t.Errorf("the version without a policy gives %v", s.side.all())
	}
	s.follow(s.publishAfterALook(everything))
	s.sees(healthy)
	before := s.side.all()[answered]
	time.Sleep(s.phase / 2)
	if s.side.all()[answered] == before {
		s.t.Error("the version whose policy loads again gets no answer")
	}
}

func olderBundleComesBack(s *stage) {
	s.running()
	old := s.newest
	s.follow(s.publish(everything))
	s.follows = nil
	s.waitSaved()
	s.system.putBack(old)
	s.sees(degraded, olderBundle)
	s.afterALook()
	s.rest(1)
	s.follow(s.publishAfterALook(everything))
	s.sees(healthy)
	time.Sleep(s.phase / 2)
}

func damagedSavedBundle(s *stage) {
	end := s.running()
	time.Sleep(s.phase / 2)
	end()
	s.stop()
	damaged := s.system.damageSaved()
	before := s.requestsFor(damaged)
	s.mayGoBackTo(versions{})
	s.follow(s.launch())
	if s.requestsFor(damaged) == before {
		s.t.Errorf("nobody asked the storage for %s, so nobody saw the damage", damaged)
	}
	s.sees(healthy)
	s.steady()
	time.Sleep(s.phase / 2)
}

func meanPolicies(s *stage) {
	s.running()
	s.aside(meanLock, meanCallers...)
	time.Sleep(s.phase)
	s.follow(s.publishAfterALook(everything))
	time.Sleep(s.phase / 2)
	if s.side.all()[limited] == 0 {
		s.t.Errorf("the mean policies give %v, so this run proves nothing", s.side.all())
	}
}

func changesDuringSlowPolicy(s *stage) {
	s.running()
	s.aside(slowLock)
	for number := range slowChanges {
		s.rest(0.5)
		s.publish(change{policy: true, roles: number%5 == 4})
	}
	s.follow(s.publishAfterALook(everything))
	time.Sleep(s.phase / 2)
}

func manyChanges(s *stage) {
	publishes := make([]func(), s.changes)
	order := make([]generation, s.changes)
	s.publish(change{})
	first := s.newest
	for i := range order {
		order[i] = s.next(change{policy: i%2 == 0})
	}
	s.prepareAll(order, publishes)
	newest := s.newest
	s.newest = first
	s.launch()
	s.follow(time.Now())
	s.follows, s.newest = nil, newest
	s.steady()
	ticker := time.NewTicker(s.changeEvery)
	defer ticker.Stop()
	for i, publish := range publishes {
		<-ticker.C
		if i == len(publishes)-1 {
			s.afterALook()
		}
		publish()
	}
	s.follow(time.Now())
	time.Sleep(s.phase / 2)
	const shareOfLooks = 4
	looks := int(time.Duration(s.changes) * s.changeEvery / (time.Duration(s.poll) * time.Second))
	if seen := s.main.versions(); seen < looks/shareOfLooks {
		s.t.Errorf("the answers come from only %d bundles", seen)
	}
}

func (s *stage) prepareAll(order []generation, publishes []func()) {
	const atOnce = 8
	var group sync.WaitGroup
	for worker := range atOnce {
		group.Go(func() {
			for i := worker; i < len(order); i += atOnce {
				publishes[i] = s.system.prepare(order[i])
			}
		})
	}
	group.Wait()
}

func largeReplacement(s *stage) {
	publishes := []func(){}
	s.publish(change{})
	first := s.newest
	for range largeChanges {
		publishes = append(publishes, s.system.prepare(s.next(change{roles: true})))
	}
	s.newest = first
	s.launch()
	s.follow(time.Now())
	s.waitSaved()
	s.follows = nil
	s.steady()
	for _, publish := range publishes {
		s.afterALook()
		publish()
		s.next(change{roles: true})
		s.follow(time.Now())
	}
	time.Sleep(s.phase / 2)
}

func silentReceiver(s *stage) {
	s.running()
	var hung atomic.Int64
	s.lab.Receiver.Gate.Set(func(lab.Request) lab.Act {
		hung.Add(1)
		return hanging
	})
	time.Sleep(s.phase)
	s.follow(s.publishAfterALook(everything))
	if hung.Load() == 0 {
		s.t.Error("nobody sent a record to the silent receiver, so this run proves nothing")
	}
	s.receive()
	time.Sleep(s.phase / 2)
}

func stopWhileBusy(s *stage) { s.stopAndStart(true) }

func stopWithoutChange(s *stage) { s.stopAndStart(false) }

func (s *stage) changeWhileAway(withChange bool) (publish func()) {
	if !withChange {
		return func() {}
	}
	return s.system.prepare(s.next(everything))
}

func (s *stage) stopAndStart(withChange bool) {
	s.running()
	began := time.Now()
	s.aside(slowLock)
	time.Sleep(s.phase / 2)
	publish := s.changeWhileAway(withChange)
	s.stop()
	s.mayGoBackToSaved()
	publish()
	s.follow(s.launch())
	s.sees(healthy)
	time.Sleep(time.Until(began.Add(phasesWithRestart * s.phase)))
}

func killAndRestart(s *stage) { s.killAndStart(true) }

func killWithoutChange(s *stage) { s.killAndStart(false) }

func (s *stage) killAndStart(withChange bool) {
	s.running()
	began := time.Now()
	time.Sleep(s.phase / 2)
	publish := s.changeWhileAway(withChange)
	s.kill()
	s.mayGoBackToSaved()
	publish()
	s.follow(s.launch())
	s.sees(healthy)
	time.Sleep(time.Until(began.Add(phasesWithRestart * s.phase)))
}

func hostileQuestionsArrive(s *stage) {
	s.running()
	var group sync.WaitGroup
	done := make(chan struct{})
	for _, attack := range s.system.hostile() {
		group.Go(func() {
			for times := 1; ; times++ {
				status := s.attack(attack)
				select {
				case <-done:
					s.t.Logf("%s: sent %d times, and the last one gives %d", attack.name, times, status)
					return
				case <-time.After(attackPause):
				}
			}
		})
	}
	time.Sleep(s.phase)
	s.follow(s.publishAfterALook(everything))
	close(done)
	group.Wait()
	time.Sleep(s.phase / 2)
}

func (s *stage) attack(a attack) (status int) {
	c := newConnection(s.system.program().PublicAddress(), s.lab.Authority.Roots)
	defer c.close()
	status, body, err := c.try(a.wire, time.Now().Add(readyLimit))
	if s.node() != nil && (err != nil || status != a.status) {
		s.t.Errorf("the attack %s gives %d %s %v", a.name, status, body, err)
	}
	return status
}

func tooManyQuestions(s *stage) {
	s.publish(change{})
	s.launch()
	s.follow(time.Now())
	s.waitSaved()
	s.follows = nil
	s.rate = overload * s.capacity()
	end := s.steady()
	time.Sleep(s.phase / 2)
	s.follow(s.publishAfterALook(everything))
	end()
	const leastShare = 0.1
	counts := s.main.all()
	if tooMany := countOf(counts, unanswered...); float64(tooMany) < leastShare*float64(tooMany+counts[answered]) {
		s.t.Errorf("the load was not too much: %v", counts)
	}
}

type fault struct {
	number int
	name   string
	run    func(s *stage)
}

var faults = []fault{
	{1, "start without a saved bundle", startWithoutSavedBundle},
	{2, "restart without the storage", restartWithoutStorage},
	{3, "a long time without the storage", longOutage},
	{4, "damaged and foreign and broken bundles", wrongBundles},
	{5, "an older bundle comes back", olderBundleComesBack},
	{6, "the saved bundle is damaged", damagedSavedBundle},
	{7, "policies without an end", meanPolicies},
	{8, "changes during a slow policy", changesDuringSlowPolicy},
	{9, "one thousand changes", manyChanges},
	{10, "a new data set of one million entries", largeReplacement},
	{11, "the receiver of the records is silent", silentReceiver},
	{12, "stop while busy", stopWhileBusy},
	{13, "kill and restart", killAndRestart},
	{14, "hostile questions", hostileQuestionsArrive},
	{15, "two times too many questions", tooManyQuestions},
}
