package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"
)

type measured struct {
	Rate      float64 `json:"rate"`
	PerSecond float64 `json:"per_second"`
	P50       float64 `json:"p50_us"`
	P90       float64 `json:"p90_us"`
	P99       float64 `json:"p99_us"`
	P999      float64 `json:"p999_us"`
	LateP99   float64 `json:"late_p99_us"`
	Idle      float64 `json:"idle_share"`
	Done      int     `json:"done"`
	Unsent    int     `json:"unsent"`
	CPU       float64 `json:"server_cpu_us"`
	Foreign   float64 `json:"foreign_cpus"`
}

type run struct {
	Series  time.Time `json:"series"`
	Check   string    `json:"check"`
	Round   int       `json:"round"`
	Role    string    `json:"role"`
	Void    []string  `json:"void"`
	Failed  []string  `json:"failed"`
	Memory  float64   `json:"peak_memory_mb"`
	Changes *struct {
		Published int       `json:"published"`
		Seen      int       `json:"seen"`
		Delays    []float64 `json:"delays_s"`
	} `json:"changes"`
	Phases map[string]measured `json:"phases"`
}

type key struct {
	series time.Time
	check  string
	round  int
}

type line struct {
	check, system    string
	rate, half, high ratio
	memory           float64
	control          [3]ratio
	problems         []string
}

const (
	reference     = "opa"
	control       = "opa-again"
	publishedOnly = "rules"
	memoryCheck   = "memory"
	memoryLimit   = 1000
	margin        = 1.10
	unsentShare   = 0.001
	tooFew        = "does not count: fewer than two (2) pairs"
	unsteady      = "does not count: the control varies too much"
)

func main() {
	source := flag.String("in", "results.jsonl", "")
	flag.Parse()
	runs := read(*source)
	fmt.Print(page(runs))
}

func read(path string) []run {
	file, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	var runs []run
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 16<<20)
	for lines.Scan() {
		var r run
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			log.Fatal(err)
		}
		runs = append(runs, r)
	}
	return runs
}

func column[T any](list []T, value func(T) float64) []float64 {
	var values []float64
	for _, item := range list {
		values = append(values, value(item))
	}
	return values
}

func compare(runs []run, check, system string) line {
	l := line{check: check, system: system}
	good := map[key]map[string]run{}
	for _, r := range runs {
		if r.Check != check || r.Role == "pilot" {
			continue
		}
		if r.Role == system || r.Role == reference {
			for _, failure := range r.Failed {
				l.problems = append(l.problems, r.Role+": "+failure)
			}
		}
		if len(r.Void) > 0 {
			continue
		}
		at := key{r.Series, r.Check, r.Round}
		if good[at] == nil {
			good[at] = map[string]run{}
		}
		good[at][r.Role] = r
	}
	pairs := func(role string) (ours, theirs []run) {
		for _, round := range good {
			first, hasFirst := round[role]
			second, hasSecond := round[reference]
			if hasFirst && hasSecond {
				ours, theirs = append(ours, first), append(theirs, second)
			}
		}
		return ours, theirs
	}
	ratios := func(role string) [3]ratio {
		ours, theirs := pairs(role)
		of := func(value func(run) float64) ratio { return ratioOf(column(ours, value), column(theirs, value)) }
		return [3]ratio{
			of(func(r run) float64 { return r.Phases["full"].PerSecond }),
			of(func(r run) float64 { return r.Phases["half"].P99 }),
			of(func(r run) float64 { return r.Phases["three-quarters"].P99 }),
		}
	}
	mine := ratios(system)
	l.rate, l.half, l.high, l.control = mine[0], mine[1], mine[2], ratios(control)
	ours, _ := pairs(system)
	for _, r := range ours {
		l.memory = max(l.memory, r.Memory)
		for name, m := range r.Phases {
			if float64(m.Unsent) > unsentShare*m.Rate*float64(m.Done+1)/max(m.PerSecond, 1) {
				l.problems = append(l.problems, fmt.Sprintf("%s did not keep up with %.0f a second in %s", system, m.Rate, name))
			}
		}
	}
	return l
}

func (l line) verdict() string {
	control := l.control[0].within(0.05) && l.control[1].within(0.10) && l.control[2].within(0.10)
	passed := l.rate.low >= 1 && l.half.high <= margin && l.high.high <= margin
	switch {
	case l.check == publishedOnly:
		return "published only"
	case len(l.problems) > 0:
		return "**loss**"
	case l.check == memoryCheck && l.memory >= memoryLimit:
		return "**loss**"
	case l.check == memoryCheck && l.memory > 0:
		return "passed"
	case l.rate.pairs < 2 || l.control[0].pairs < 2:
		return tooFew
	case !control:
		return unsteady
	case passed:
		return "passed"
	}
	return "**loss**"
}

func page(runs []run) string {
	var checks, systems []string
	for _, r := range runs {
		if !slices.Contains(checks, r.Check) {
			checks = append(checks, r.Check)
		}
		if r.Role != "pilot" && r.Role != reference && r.Role != control && !slices.Contains(systems, r.Role) {
			systems = append(systems, r.Role)
		}
	}
	var lines []line
	for _, check := range checks {
		for _, system := range systems {
			if slices.ContainsFunc(runs, func(r run) bool { return r.Check == check && r.Role == system }) {
				lines = append(lines, compare(runs, check, system))
			}
		}
	}
	slices.SortStableFunc(lines, func(a, b line) int { return cmp.Compare(order(a.verdict()), order(b.verdict())) })
	var text strings.Builder
	text.WriteString("# p2p-d and OPA v1.23.3\n\nLosses come first. Each ratio is the system divided by OPA, with its 95 percent range from all pairs of runs.\n\n")
	text.WriteString("- More questions per second are better, so the low end must be 1 or more.\n- Less time is better, so the high end of the 99 percent time must be 1.10 or less.\n- For the check memory, only the highest memory of all runs counts. It must be below 1,000 MB.\n\n")
	text.WriteString("| Check | System | Verdict | Questions per second | 99 percent time at 50% | 99 percent time at 75% | Pairs |\n|---|---|---|---|---|---|---|\n")
	for _, l := range lines {
		fmt.Fprintf(&text, "| %s | %s | %s | %s | %s | %s | %d |\n", l.check, l.system, l.verdict(), l.rate, l.half, l.high, l.rate.pairs)
	}
	text.WriteString("\n## Control: OPA against itself\n\nBoth ends must stay within 5 percent for questions, and within 10 percent for times.\n\n")
	text.WriteString("| Check | Questions per second | 99 percent time at 50% | 99 percent time at 75% |\n|---|---|---|---|\n")
	for _, check := range checks {
		c := compare(runs, check, control).control
		fmt.Fprintf(&text, "| %s | %s | %s | %s |\n", check, c[0], c[1], c[2])
	}
	text.WriteString(middles(runs, checks))
	text.WriteString(problems(lines))
	return text.String()
}

func order(verdict string) int {
	return slices.Index([]string{"**loss**", tooFew, unsteady, "passed", "published only"}, verdict)
}

func problems(lines []line) string {
	var text strings.Builder
	for _, l := range lines {
		slices.Sort(l.problems)
		for _, problem := range slices.Compact(l.problems) {
			fmt.Fprintf(&text, "- %s: %s\n", l.check, problem)
		}
	}
	if text.Len() == 0 {
		return ""
	}
	return "\n## Failures\n\n" + text.String()
}
