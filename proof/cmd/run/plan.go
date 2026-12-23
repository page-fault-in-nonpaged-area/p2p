package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"
)

type plan struct {
	Checks  []string `json:"checks"`
	Rounds  int      `json:"rounds"`
	Pilots  int      `json:"pilots"`
	Warm    float64  `json:"warm_s"`
	Open    float64  `json:"open_s"`
	Full    float64  `json:"full_s"`
	Changes float64  `json:"changes_s"`
	NoCheck bool     `json:"no_check"`
}

const settle = time.Second

var countedChecks = []string{"entries-100k", "entries-1m", "locks-10k", "change-one", "change-all"}

var plans = map[string]plan{
	"once":   {Checks: append(countedChecks, "rules", "memory"), Rounds: 1, Pilots: 1, Warm: 1, Open: 2, Full: 2, Changes: 11},
	"short":  {Checks: countedChecks, Rounds: 3, Pilots: 1, Warm: 30, Open: 5, Full: 5, Changes: 15},
	"full":   {Checks: append(countedChecks, "rules"), Rounds: 10, Pilots: 3, Warm: 30, Open: 10, Full: 10, Changes: 30},
	"memory": {Checks: []string{"memory"}, Rounds: 3, Pilots: 1, Warm: 5, Changes: 30},
}

func readPlan(name string) plan {
	if known, found := plans[name]; found {
		return known
	}
	var made plan
	readJSON(name, &made)
	return made
}

func readSetups(name string) map[string]map[string]setup {
	var setups map[string]map[string]setup
	readJSON(name, &setups)
	return setups
}

func readJSON(name string, into any) {
	raw, err := os.ReadFile(name)
	must(err)
	must(json.Unmarshal(raw, into))
}

func (p plan) phases(check string, capacity float64) []phase {
	open, full := p.Open, p.Full
	if strings.HasPrefix(check, "change-") || check == "memory" {
		open, full = p.Changes, p.Changes
	}
	list := []phase{{Name: "check", Once: true, Seconds: 60}, {Name: "warm", Seconds: p.Warm}, {Name: "full", Seconds: full}}
	if p.NoCheck {
		list = list[1:]
	}
	if capacity == 0 {
		return list
	}
	return append(list,
		phase{Name: "half", Rate: capacity * 0.5, Seconds: open, Pause: settle},
		phase{Name: "three-quarters", Rate: capacity * 0.75, Seconds: open, Pause: settle})
}

func (l *lab) follow(p plan, setups map[string]map[string]setup, systems []string) {
	for _, check := range p.Checks {
		capacity := l.pilot(p, check, setups[check]["opa"])
		for round := range p.Rounds {
			for place, system := range rotated(systems, round) {
				s, known := setups[check][strings.TrimSuffix(system, "-again")]
				if !known {
					continue
				}
				l.repeat(s, check, p.phases(check, capacity), result{Round: round, Place: place, Role: system})
			}
		}
	}
}

func (l *lab) pilot(p plan, check string, s setup) float64 {
	if p.Pilots == 0 {
		return 0
	}
	var rates []float64
	for round := range p.Pilots {
		r := l.repeat(s, check, p.phases(check, 0), result{Round: round, Role: "pilot"})
		rates = append(rates, r.Phases["full"].PerSecond)
	}
	slices.Sort(rates)
	return rates[len(rates)/2]
}

func (l *lab) repeat(s setup, check string, phases []phase, as result) result {
	for try := 0; ; try++ {
		r := l.once(s, check, phases)
		r.Round, r.Place, r.Role = as.Round, as.Place, as.Role
		must(l.out.Encode(r))
		full := r.Phases["full"]
		note("%s, round %d, %s (%s): %.0f a second, p99 %.0f us, %.1f us of CPU, start %.1f s, stop %.1f s, %.0f MB, foreign %.1f, void %v, failed %v",
			check, as.Round+1, as.Role, s.Name, full.PerSecond, full.P99, full.CPUPerCall, r.Start, r.Stop, r.Memory, full.Foreign, len(r.Void) > 0, r.Failed)
		if len(r.Void) == 0 || try == l.repeatsOfAVoid {
			return r
		}
	}
}

func rotated(systems []string, round int) []string {
	if round%2 == 1 {
		systems = slices.Clone(systems)
		slices.Reverse(systems)
	}
	return systems
}
