package faults

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

var (
	resultsPath  = flag.String("results", "", "the file to which the comparison adds one line of JSON for each run")
	givenRate    = flag.Float64("rate", 0, "the questions each second of the comparison, and of the mistake of one team. Without it, the tests first measure what the systems can do, and take half of it")
	opaReporting = flag.String("opa-reporting", "min_delay_seconds: 1, max_delay_seconds: 1, upload_size_limit_bytes: 1048576", "how OPA sends its decision logs. The default is the setting of SC-001")
	systems      = flag.String("systems", "p2p-d,opa", "the systems of the comparison")
	roundsGiven  = flag.Int("rounds", 0, "how often each system meets each fault: 3, or 10 with -long")
)

const (
	shortRounds = 3
	fullRounds  = 10
	million     = 1000000
)

type result struct {
	Time       time.Time       `json:"time"`
	Fault      int             `json:"fault"`
	Case       string          `json:"case"`
	Round      int             `json:"round"`
	System     string          `json:"system"`
	Rate       float64         `json:"rate"`
	Asked      int64           `json:"asked"`
	Unanswered int64           `json:"unanswered"`
	Share      float64         `json:"unanswered_percent"`
	Wrong      int64           `json:"wrong"`
	Again      int64           `json:"needed_a_second_connection"`
	Bundles    int             `json:"bundles_seen"`
	Passed     int64           `json:"slow_answers_after_a_newer_bundle,omitempty"`
	Crashes    int             `json:"crashes"`
	Newest     []float64       `json:"newest_after_s"`
	P50        float64         `json:"p50_ms"`
	P99        float64         `json:"p99_ms"`
	Longest    float64         `json:"longest_ms"`
	Counts     map[class]int64 `json:"counts"`
	Others     map[class]int64 `json:"other_questions,omitempty"`
	Failed     bool            `json:"failed,omitempty"`
}

func compared() form {
	if testing.Short() {
		f := alone()
		f.rate = max(f.rate, *givenRate)
		return f
	}
	return form{
		poll: 5, phase: 8 * time.Second, outage: time.Minute, rate: *givenRate, connections: 128, limit: 200 * time.Millisecond,
		people: 100000, changes: 1000, changeEvery: 50 * time.Millisecond, processors: 4,
	}
}

func (f form) forFault(number int) form {
	switch number {
	case 3:
		if *lab.Long {
			f.outage = time.Hour
		}
	case 8, 12:
		f.settings = slowIsAllowed
	case 10:
		f.people = million
	case 15:
		f.connections = 512
	}
	return f
}

func opaStage(t testing.TB, f form) *stage {
	t.Helper()
	return newStage(t, f, func(l *lab.Lab, h *history) system { return newOPASystem(t, l, h, f.people, f.poll, "") })
}

type contestant struct {
	name       string
	stage      func(t testing.TB, f form) *stage
	smallStage func(t testing.TB, f form) *stage
}

var contestants = []contestant{{"p2p-d", nodeStage, smallNodeStage}, {"opa", opaStage, smallOPAStage}}

func rounds() int {
	switch {
	case *roundsGiven > 0:
		return *roundsGiven
	case *lab.Long:
		return fullRounds
	}
	return shortRounds
}

func TestCompare(t *testing.T) {
	if *opaPath == "" {
		t.Skip("this test needs -opa, and the machine for itself")
	}
	f := compared()
	if f.rate == 0 {
		f.rate = steadyRate(t, f)
	}
	if f.rate <= 0 {
		t.Fatal("nothing measured the rate, because -run leaves it out. Add it, as in -run 'TestCompare/(capacity|Fault03)', or give -rate")
	}
	all := append(slices.Clone(faults), fault{6, "the disk is full", fullDisk},
		fault{12, "stop without a new bundle", stopWithoutChange}, fault{13, "kill without a new bundle", killWithoutChange})
	for _, fault := range all {
		t.Run(fmt.Sprintf("Fault%02d %s", fault.number, fault.name), func(t *testing.T) {
			results := map[string][]result{}
			for round := range rounds() {
				order := slices.Clone(contestants)
				if round%2 == 1 {
					slices.Reverse(order)
				}
				for _, one := range order {
					if !slices.Contains(strings.Split(*systems, ","), one.name) {
						continue
					}
					t.Run(fmt.Sprintf("%s round %d", one.name, round+1), func(t *testing.T) {
						r := result{Time: time.Now(), Fault: fault.number, Case: fault.name, Round: round + 1, System: one.name, Failed: true}
						defer func() {
							if t.Skipped() {
								return
							}
							results[one.name] = append(results[one.name], r)
							keep(t, r)
						}()
						meet(t, one, fault, f.forFault(fault.number), &r)
					})
				}
			}
			if len(results["p2p-d"]) > 0 && len(results["opa"]) > 0 {
				compareMiddles(t, fault, results["p2p-d"], results["opa"])
			}
		})
	}
}

func TestCostOfTheSlowPolicies(t *testing.T) {
	if *opaPath == "" {
		t.Skip("this test needs -opa, and the machine for itself")
	}
	const asked = 40
	f := compared()
	f.settings, f.limit = slowIsAllowed, 5*time.Second
	for _, one := range contestants {
		t.Run(one.name, func(t *testing.T) {
			s := one.stage(t, f)
			s.publish(change{})
			s.launch()
			s.follow(time.Now())
			cost := func(name string, ask func(number int64) question) {
				counts, times := newTally(), []time.Duration{}
				l := s.loadOf(counts, 0, nil)
				for number := range int64(asked) {
					asked := time.Now()
					l.one(s.probing, ask(number), asked)
					times = append(times, time.Since(asked))
				}
				slices.Sort(times)
				t.Logf("one question to %s costs %s: %v", name, times[len(times)/2], counts.all())
			}
			for _, lock := range []string{mainLock, slowLock} {
				cost(lock, func(number int64) question {
					q := personQuestion(number, f.people)
					q.lock = lock
					return q
				})
			}
			for _, caller := range meanCallers {
				cost(meanLock+" as "+caller, func(int64) question { return question{lock: meanLock, caller: caller} })
			}
		})
	}
}

func steadyRate(t *testing.T, f form) float64 {
	t.Helper()
	slowest := 0.0
	for _, one := range contestants {
		t.Run("capacity of "+one.name, func(t *testing.T) {
			s := one.stage(t, f)
			s.publish(change{})
			s.launch()
			s.follow(time.Now())
			if rate := s.capacity(); slowest == 0 || rate < slowest {
				slowest = rate
			}
		})
	}
	return slowest * shareOfRate
}

func meet(t *testing.T, one contestant, fault fault, f form, r *result) {
	make := one.stage
	if fault.name == "the disk is full" {
		make = one.smallStage
	}
	s := make(t, f)
	defer s.fillIn(r)
	fault.run(s)
	s.finish()
	r.Failed = t.Failed()
}

func milliseconds(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (s *stage) fillIn(r *result) {
	r.Rate, r.Crashes, r.Counts, r.Others = s.rate, s.crashes, s.main.all(), s.side.all()
	for _, count := range r.Counts {
		r.Asked += count
	}
	r.Unanswered = countOf(r.Counts, append(slices.Clone(unanswered), strange)...)
	r.Share = 100 * float64(r.Unanswered) / float64(max(r.Asked, 1))
	r.Wrong = r.Counts[wrong] + r.Others[wrong] + s.probes.all()[wrong]
	r.Again, r.Bundles, r.Passed = s.main.again, s.main.versions(), s.side.passed
	r.P50, r.P99, r.Longest = milliseconds(s.main.within(0.5)), milliseconds(s.main.within(0.99)), milliseconds(s.main.longest)
	for _, took := range s.follows {
		r.Newest = append(r.Newest, took.Seconds())
	}
	for name, examples := range map[string]map[class]string{"load": s.main.examples, "others": s.side.examples, "probes": s.probes.examples} {
		for kind, example := range examples {
			s.t.Logf("%s, %s: %s", name, kind, example)
		}
	}
	if s.node() != nil && (r.Wrong > 0 || r.Counts[strange]+r.Others[strange] > 0) {
		s.t.Errorf("p2p-d gives wrong or strange answers: %v %v", r.Counts, r.Others)
	}
}

func keep(t *testing.T, r result) {
	t.Helper()
	line, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s", line)
	if *resultsPath == "" {
		return
	}
	file, err := os.OpenFile(*resultsPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.Write(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
}

func middle(results []result, value func(r result) float64) float64 {
	values := make([]float64, 0, len(results))
	for _, r := range results {
		values = append(values, value(r))
	}
	slices.Sort(values)
	if len(values) == 0 {
		return 0
	}
	return (values[len(values)/2] + values[(len(values)-1)/2]) / 2
}

func lastNewest(r result) float64 {
	if len(r.Newest) == 0 {
		return followLimit.Seconds()
	}
	return r.Newest[len(r.Newest)-1]
}

func compareMiddles(t *testing.T, fault fault, node, opa []result) {
	t.Helper()
	const (
		usualMargin    = 0.1
		overloadMargin = 1
		slower         = 1.1
	)
	margin := usualMargin
	if fault.number == 15 {
		margin = overloadMargin
	}
	share := func(r result) float64 { return r.Share }
	crashes := func(r result) float64 { return float64(r.Crashes) }
	t.Logf("middle of the unanswered: p2p-d %.3f%%, OPA %.3f%%. Newest bundle: p2p-d %.2f s, OPA %.2f s. Crashes: p2p-d %.0f, OPA %.0f. Wrong: p2p-d %.0f, OPA %.0f",
		middle(node, share), middle(opa, share), middle(node, lastNewest), middle(opa, lastNewest), middle(node, crashes), middle(opa, crashes),
		middle(node, func(r result) float64 { return float64(r.Wrong) }), middle(opa, func(r result) float64 { return float64(r.Wrong) }))
	if middle(node, share) > middle(opa, share)+margin {
		t.Errorf("p2p-d leaves more questions without an answer than OPA")
	}
	if middle(node, lastNewest) > slower*middle(opa, lastNewest) {
		t.Errorf("p2p-d answers later from the newest bundle than OPA")
	}
	if middle(node, crashes) > middle(opa, crashes) {
		t.Errorf("p2p-d crashes more often than OPA")
	}
}

func TestLongOutage(t *testing.T) {
	if !*lab.Long {
		t.Skip("this test needs -long")
	}
	t.Parallel()
	f := alone()
	f.outage, f.rate = time.Hour, 1000
	s := nodeStage(t, f)
	longOutage(s)
	s.finish()
	s.mustBeRight()
}
