package main

import (
	"fmt"
	"slices"
	"strings"
)

func middle(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[len(values)/2]
}

func middles(runs []run, checks []string) string {
	var text strings.Builder
	text.WriteString("\n## Middle values of the runs that count\n\nTimes are in microseconds. The processor time is per question, for the system alone.\n\n")
	text.WriteString("| Check | System | Runs | Void | Per second | CPU | 50%: median | 90 | 99 | 99.9 | 75%: median | 90 | 99 | 99.9 | Memory, MB | Changes seen | Generator idle | Sent late, 99 percent |\n")
	text.WriteString("|" + strings.Repeat("---|", 18) + "\n")
	for _, check := range checks {
		var roles []string
		for _, r := range runs {
			if r.Check == check && r.Role != "pilot" && !slices.Contains(roles, r.Role) {
				roles = append(roles, r.Role)
			}
		}
		for _, role := range roles {
			text.WriteString(row(runs, check, role))
		}
	}
	return text.String()
}

func row(runs []run, check, role string) string {
	var counted []run
	void := 0
	for _, r := range runs {
		switch {
		case r.Check != check || r.Role != role:
		case len(r.Void) > 0:
			void++
		default:
			counted = append(counted, r)
		}
	}
	of := func(phase string, value func(measured) float64) float64 {
		return middle(column(counted, func(r run) float64 { return value(r.Phases[phase]) }))
	}
	published, seen := 0, 0
	for _, r := range counted {
		if r.Changes != nil {
			published, seen = published+r.Changes.Published, seen+r.Changes.Seen
		}
	}
	text := fmt.Sprintf("| %s | %s | %d | %d | %.0f | %.1f |", check, role, len(counted), void,
		of("full", func(m measured) float64 { return m.PerSecond }), of("full", func(m measured) float64 { return m.CPU }))
	for _, phase := range []string{"half", "three-quarters"} {
		for _, value := range []func(measured) float64{
			func(m measured) float64 { return m.P50 }, func(m measured) float64 { return m.P90 },
			func(m measured) float64 { return m.P99 }, func(m measured) float64 { return m.P999 },
		} {
			text += fmt.Sprintf(" %.0f |", of(phase, value))
		}
	}
	return text + fmt.Sprintf(" %.0f | %d of %d | %.2f | %.0f |\n", middle(column(counted, func(r run) float64 { return r.Memory })), seen, published,
		of("full", func(m measured) float64 { return m.Idle }), of("three-quarters", func(m measured) float64 { return m.LateP99 }))
}
