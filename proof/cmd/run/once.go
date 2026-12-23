package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/tally"
)

type phase struct {
	Name    string        `json:"name"`
	Rate    float64       `json:"rate"`
	Seconds float64       `json:"seconds"`
	Pause   time.Duration `json:"pause"`
	Once    bool          `json:"once"`
}

type measured struct {
	Rate       float64 `json:"rate"`
	PerSecond  float64 `json:"per_second"`
	P50        float64 `json:"p50_us"`
	P90        float64 `json:"p90_us"`
	P99        float64 `json:"p99_us"`
	P999       float64 `json:"p999_us"`
	LateP99    float64 `json:"late_p99_us"`
	Idle       float64 `json:"idle_share"`
	Done       int     `json:"done"`
	Unsent     int     `json:"unsent"`
	Wrong      int     `json:"wrong"`
	Example    string  `json:"example,omitempty"`
	CPUPerCall float64 `json:"server_cpu_us"`
	Foreign    float64 `json:"foreign_cpus"`
	OnServer   float64 `json:"foreign_cpus_on_server"`
}

type result struct {
	Series   time.Time           `json:"series"`
	Time     time.Time           `json:"time"`
	Check    string              `json:"check"`
	Round    int                 `json:"round"`
	Place    int                 `json:"place"`
	Role     string              `json:"role"`
	Setup    setup               `json:"setup"`
	Void     []string            `json:"void,omitempty"`
	Failed   []string            `json:"failed,omitempty"`
	Phases   map[string]measured `json:"phases"`
	Asked    tally.Tally         `json:"asked"`
	Recorded tally.Report        `json:"recorded"`
	Start    float64             `json:"start_s"`
	Stop     float64             `json:"stop_s"`
	Memory   float64             `json:"peak_memory_mb"`
	Changes  *changes            `json:"changes,omitempty"`
	Log      string              `json:"log,omitempty"`
}

func (l *lab) once(s setup, check string, phases []phase) result {
	r := result{Series: l.series, Time: time.Now(), Check: check, Setup: s, Phases: map[string]measured{}}
	folder := filepath.Join(l.work, check)
	l.report(true)
	l.publish(s, check, 0)
	ctx, cancel := context.WithCancel(context.Background())
	var helpers sync.WaitGroup
	if s.System == question.Node {
		helpers.Go(func() { l.schedule(ctx, "/v1/bundle/pull") })
		helpers.Go(func() { l.schedule(ctx, "/v1/records/send") })
	}
	began := time.Now()
	system := l.start(s, check)
	r.Start = time.Since(began).Seconds()
	helpers.Go(func() { r.Memory = system.peak(ctx) })

	passes, err := question.ReadPasses(folder)
	must(err)
	probing := &probe{lab: l, setup: s, passes: passes}
	refused, err := question.Read(folder, question.RefusedFile)
	must(err)
	canary, err := question.Read(folder, question.CanaryFile)
	must(err)
	questions, err := question.Read(folder, question.QuestionsFile)
	must(err)
	r.Failed = append(probing.refusals(refused), probing.forgeries(questions)...)
	if len(canary) > 0 {
		helpers.Go(func() { r.Changes = probing.change(ctx, check, canary) })
	}
	r.Asked = l.load(system, folder, phases, r.Phases)
	cancel()
	helpers.Wait()
	r.Asked.Join(probing.tally)
	r.Stop, r.Log = system.stop()
	r.Recorded = l.report(true)
	l.judge(&r)
	return r
}

func (l *lab) judge(r *result) {
	for name, m := range r.Phases {
		if m.Wrong > 0 {
			r.Failed = append(r.Failed, fmt.Sprintf("%d wrong answers in %s: %s", m.Wrong, name, m.Example))
		}
		if m.Foreign > l.maxForeign && name != "check" && name != "warm" {
			r.Void = append(r.Void, fmt.Sprintf("other work used %.1f processors in %s", m.Foreign, name))
		}
	}
	if r.Recorded.Tally != r.Asked {
		r.Failed = append(r.Failed, fmt.Sprintf("%d decisions, but %d records", r.Asked.Count, r.Recorded.Count))
	}
	if r.Recorded.Secrets > 0 {
		r.Failed = append(r.Failed, "a record holds a secret")
	}
}

func (l *lab) load(system *running, folder string, phases []phase, results map[string]measured) tally.Tally {
	form, err := json.Marshal(system.setup.form())
	must(err)
	todo, err := json.Marshal(phases)
	must(err)
	command := exec.Command("taskset", "--cpu-list", l.loadCPUs, filepath.Join(l.bin, "load"), "-workload", folder, "-address", address,
		"-authority", filepath.Join(l.keys(), "ca.crt"), "-threads", fmt.Sprint(l.threads), "-connections", fmt.Sprint(l.connections),
		"-form", string(form), "-phases", string(todo))
	command.Stderr = os.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	out, err := command.StdoutPipe()
	must(err)
	must(command.Start())
	l.helpers["load"] = command.Process.Pid
	defer delete(l.helpers, "load")
	var line struct {
		Begins string      `json:"begins"`
		Phase  string      `json:"phase"`
		Asked  tally.Tally `json:"asked"`
	}
	var before usage
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		line.Begins, line.Phase = "", ""
		must(json.Unmarshal(lines.Bytes(), &line))
		switch {
		case line.Begins != "":
			before = l.usage(system)
		case line.Phase != "":
			after := l.usage(system)
			var m measured
			must(json.Unmarshal(lines.Bytes(), &m))
			seconds := after.at.Sub(before.at).Seconds()
			m.CPUPerCall = (after.container - before.container) * 1e6 / float64(max(m.Done, 1))
			m.Foreign = (after.all - before.all - (after.ours - before.ours) - (after.container - before.container)) / seconds
			m.OnServer = (after.server - before.server - (after.container - before.container)) / seconds
			results[line.Phase] = m
		}
	}
	if err := command.Wait(); err != nil {
		must(fmt.Errorf("the generator failed: %w\n%s", err, docker("logs", "--tail", "20", container)))
	}
	return line.Asked
}

func (l *lab) usage(system *running) usage {
	u := usage{at: time.Now(), container: field(filepath.Join(system.group, "cpu.stat"), "usage_usec") / 1e6}
	u.all, u.server = busy(cpuList(l.serverCPUs))
	for _, pid := range l.helpers {
		u.ours += processSeconds(pid)
	}
	return u
}

func (r *running) memory() float64 { return field(filepath.Join(r.group, "memory.stat"), "anon") / 1e6 }

func (r *running) peak(ctx context.Context) float64 {
	ticks := time.NewTicker(200 * time.Millisecond)
	defer ticks.Stop()
	for {
		r.highest = max(r.highest, r.memory())
		select {
		case <-ctx.Done():
			return r.highest
		case <-ticks.C:
		}
	}
}
