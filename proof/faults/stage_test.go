package faults

import (
	"net/http"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

func TestMain(m *testing.M) { os.Exit(lab.Main(m)) }

const (
	readyLimit  = 40 * time.Second
	followLimit = time.Minute
	probePause  = 5 * time.Millisecond
	sideRate    = 20
)

type form struct {
	poll        int
	phase       time.Duration
	outage      time.Duration
	rate        float64
	connections int
	limit       time.Duration
	people      int
	changes     int
	changeEvery time.Duration
	processors  int
	records     bool
	settings    lab.Settings
}

type stage struct {
	form
	t       testing.TB
	lab     *lab.Lab
	system  system
	history *history
	main    *tally
	side    *tally
	probes  *tally
	probing *connection
	probed  int64
	newest  generation
	act     *lab.Act
	looks   chan struct{}
	mutex   sync.Mutex
	asked   map[string]int
	met     int
	crashes int
	follows []time.Duration
	begun   []func()
	disk    *smallDisk
}

func newStage(t testing.TB, f form, build func(l *lab.Lab, h *history) system) *stage {
	t.Helper()
	l := lab.New(t)
	if f.processors > 0 {
		l.Processors = f.processors
	}
	s := &stage{form: f, t: t, lab: l, history: newHistory(), main: newTally(), side: newTally(), probes: newTally(), looks: make(chan struct{}, 1), asked: map[string]int{}}
	s.receive()
	if !f.records {
		s.main.ids, s.side.ids, s.probes.ids = nil, nil, nil
	}
	s.system = build(l, s.history)
	s.system.gate().Set(s.pass)
	s.probing = newConnection(s.system.program().PublicAddress(), l.Authority.Roots)
	t.Cleanup(s.end)
	return s
}

func (s *stage) receive() {
	s.lab.Receiver.Gate.Open()
	if !s.records {
		s.lab.Receiver.Gate.Set(func(lab.Request) lab.Act { return lab.Act{Status: http.StatusNoContent} })
	}
}

func (s *stage) end() {
	s.probing.close()
	for _, end := range s.begun {
		end()
	}
}

func (s *stage) node() *nodeSystem {
	n, _ := s.system.(*nodeSystem)
	return n
}

func (s *stage) pass(r lab.Request) lab.Act {
	if s.system.isLook(r) {
		select {
		case s.looks <- struct{}{}:
		default:
		}
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.asked[r.Object]++
	if s.act == nil {
		return lab.Act{}
	}
	s.met++
	return *s.act
}

func (s *stage) requestsFor(object string) int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.asked[object]
}

func (s *stage) waitRequestFor(object string) {
	s.t.Helper()
	before := s.requestsFor(object)
	if !lab.Until(readyLimit, func() bool { return s.requestsFor(object) > before }) {
		s.t.Errorf("nobody asks the storage for %s", object)
	}
}

func (s *stage) metTheCut() bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.met > 0
}

func (s *stage) afterALook() {
	s.t.Helper()
	select {
	case <-s.looks:
	default:
	}
	select {
	case <-s.looks:
	case <-time.After(readyLimit):
		s.t.Error("nobody looks for a bundle")
	}
	time.Sleep(100 * time.Millisecond)
}

func (s *stage) cut(act lab.Act) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.act, s.met = &act, 0
}

func (s *stage) connect() {
	s.t.Helper()
	if !lab.Until(readyLimit, s.metTheCut) {
		s.t.Error("no request met the cut storage, so this run proves nothing")
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.act = nil
}

func (s *stage) rest(times float64) {
	time.Sleep(time.Duration(times * float64(s.poll) * float64(time.Second)))
}

type change struct{ policy, roles bool }

func (s *stage) next(c change) generation {
	g := s.newest
	g.number++
	if c.policy || g.number == 1 {
		g.policy = g.number
	}
	if c.roles || g.number == 1 {
		g.roles = g.number
	}
	s.newest = g
	return g
}

func (s *stage) publish(c change) time.Time {
	s.t.Helper()
	publish := s.system.prepare(s.next(c))
	publish()
	return time.Now()
}

func (s *stage) publishAfterALook(c change) time.Time {
	s.t.Helper()
	publish := s.system.prepare(s.next(c))
	s.afterALook()
	publish()
	return time.Now()
}

func (s *stage) loadOf(t *tally, rate float64, ask func(number int64) question) load {
	return load{system: s.system, roots: s.lab.Authority.Roots, rate: rate, connections: s.connections, limit: s.limit, question: ask, tally: t}
}

func (s *stage) start(l load) (end func()) {
	end = l.begin()
	s.begun = append(s.begun, end)
	return end
}

func (s *stage) people() func(number int64) question {
	people := s.form.people
	return func(number int64) question { return personQuestion(number, people) }
}

func (s *stage) steady() (end func()) { return s.start(s.loadOf(s.main, s.rate, s.people())) }

func (s *stage) aside(lock string, callers ...string) (end func()) {
	return s.asideAt(sideRate, lock, callers...)
}

func (s *stage) asideAt(rate float64, lock string, callers ...string) (end func()) {
	l := s.loadOf(s.side, rate, func(number int64) question {
		q := personQuestion(number, s.form.people)
		q.lock = lock
		if len(callers) > 0 {
			q.caller = callers[number%int64(len(callers))]
		}
		return q
	})
	l.main = s.main
	return s.start(l)
}

func (s *stage) probe() reply {
	s.probed++
	l := s.loadOf(s.probes, 0, nil)
	return l.one(s.probing, personQuestion(s.probed, s.form.people), time.Now())
}

func (s *stage) launch() time.Time {
	s.t.Helper()
	launched := time.Now()
	s.system.program().Launch()
	for s.probe().class != answered {
		if time.Since(launched) < readyLimit {
			time.Sleep(probePause)
			continue
		}
		s.t.Fatalf("%s does not answer: %v %v", s.system.program().Name, s.probes.all(), s.probes.examples)
	}
	return launched
}

func (s *stage) follow(since time.Time) time.Duration {
	s.t.Helper()
	wanted := s.newest.shown()
	for time.Since(since) < followLimit {
		if r := s.probe(); r.class == answered && r.versions.ofPolicyAndData() == wanted {
			took := time.Since(since)
			s.follows = append(s.follows, took)
			return took
		}
		time.Sleep(probePause)
	}
	s.t.Fatalf("the answers do not reach %+v. They are at %+v", wanted, s.probes.now())
	return 0
}

func (s *stage) waitSaved() {
	s.t.Helper()
	if !lab.Until(readyLimit, s.system.savedAll) {
		s.t.Fatal("the newest bundle is not saved")
	}
}

func (s *stage) mayGoBackTo(floor versions) {
	for _, t := range []*tally{s.main, s.side, s.probes} {
		t.startAgainFrom(floor)
	}
}

func (s *stage) mayGoBackToSaved() {
	s.t.Helper()
	floor := versions{}
	if n := s.node(); n != nil {
		number, err := n.saved()
		if err != nil {
			s.t.Errorf("the saved bundle is not complete: %v", err)
		}
		g, _ := s.history.of(number)
		floor = g.shown()
		floor.bundle = g.number
	}
	s.mayGoBackTo(floor)
}

func (s *stage) stop() {
	s.t.Helper()
	s.system.program().Stop()
}

func (s *stage) kill() {
	s.t.Helper()
	s.system.program().Kill()
}

func (s *stage) sees(status string, problems ...string) {
	s.t.Helper()
	if n := s.node(); n != nil {
		n.node.WaitHealth(status, problems...)
	}
}

func (s *stage) finish() {
	s.t.Helper()
	for _, end := range s.begun {
		end()
	}
	if !s.system.program().Running() {
		s.crashes++
	}
}

func (s *stage) mustBeRight(allowed ...class) {
	s.t.Helper()
	if s.crashes > 0 {
		s.t.Errorf("%s ended by itself", s.system.program().Name)
	}
	for name, t := range map[string]*tally{"load": s.main, "other questions": s.side, "probes": s.probes} {
		counts := t.all()
		s.t.Logf("%s: %v, 99%% within %s, the longest %s", name, counts, t.within(0.99), t.longest)
		expected := slices.Clone(allowed)
		if !*noOneElse {
			expected = append(expected, busy, limited)
		}
		switch name {
		case "other questions":
			expected = append(expected, limited, busy, refused)
		case "probes":
			expected = append(expected, unready, broken)
		}
		if t.again > 0 && !slices.Contains(expected, broken) {
			s.t.Errorf("%s: %d questions needed a second connection", name, t.again)
		}
		for kind, count := range counts {
			if kind == wrong || kind == strange || kind != answered && !slices.Contains(expected, kind) {
				s.t.Errorf("%s: %d answers are %s: %s", name, count, kind, t.examples[kind])
			}
		}
	}
	if s.main.all()[answered] == 0 {
		s.t.Error("the load got no answer")
	}
	s.t.Logf("the newest bundle after %v", s.follows)
}
