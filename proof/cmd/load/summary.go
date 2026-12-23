package main

import "slices"

type Result struct {
	Phase     string  `json:"phase"`
	Rate      float64 `json:"rate"`
	Seconds   float64 `json:"seconds"`
	Done      int     `json:"done"`
	PerSecond float64 `json:"per_second"`
	P50       float64 `json:"p50_us"`
	P90       float64 `json:"p90_us"`
	P99       float64 `json:"p99_us"`
	P999      float64 `json:"p999_us"`
	Longest   float64 `json:"longest_us"`
	LateP99   float64 `json:"late_p99_us"`
	LateP999  float64 `json:"late_p999_us"`
	Idle      float64 `json:"idle_share"`
	Unsent    int     `json:"unsent"`
	Wrong     int     `json:"wrong"`
	Example   string  `json:"example,omitempty"`
}

func summary(workers []*worker, phase Phase) Result {
	r := Result{Phase: phase.Name, Rate: phase.Rate, Seconds: phase.Seconds}
	var times, late []uint32
	for _, w := range workers {
		times, late = append(times, w.times...), append(late, w.late...)
		r.Idle += float64(w.idle) / (phase.Seconds * 1e9 * float64(len(workers)))
		r.Unsent += w.unsent
		r.Wrong += w.wrong
		if w.wrong > 0 {
			r.Example = w.example
		}
	}
	slices.Sort(times)
	slices.Sort(late)
	r.Done, r.PerSecond = len(times), float64(len(times))/phase.Seconds
	r.P50, r.P90, r.P99, r.P999, r.Longest = at(times, .5), at(times, .9), at(times, .99), at(times, .999), at(times, 1)
	r.LateP99, r.LateP999 = at(late, .99), at(late, .999)
	return r
}

func at(sorted []uint32, share float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return float64(sorted[min(int(share*float64(len(sorted))), len(sorted)-1)]) / 1e3
}
