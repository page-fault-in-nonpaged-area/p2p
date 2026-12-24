package lab

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	startLimit   = 30 * time.Second
	stopLimit    = 25 * time.Second
	callLimit    = 10 * time.Second
	everySecond  = time.Second
	everyMinute  = time.Minute
	toldAtTheEnd = 3000
)

type Program struct {
	Name   string
	Folder string
	URL    string
	Local  string

	lab         *Lab
	command     []string
	environment []string
	settings    Settings
	schedule    map[string]time.Duration
	process     *exec.Cmd
	done        chan struct{}
}

type Health struct {
	Status   string         `json:"status"`
	Problems []string       `json:"problems"`
	Bundle   string         `json:"bundle"`
	Metrics  map[string]any `json:"metrics"`
}

func (l *Lab) newProgram(name, program string, arguments ...string) *Program {
	folder := l.path(name)
	l.must(os.MkdirAll(folder, 0o700))
	p := &Program{
		Name: name, Folder: folder, lab: l, command: append([]string{filepath.Join(programs, program)}, arguments...),
		environment: []string{"SSL_CERT_FILE=" + l.Authority.File, "HOME=" + folder, "GOMAXPROCS=" + strconv.Itoa(l.Processors)},
	}
	l.t.Cleanup(p.end)
	return p
}

func (p *Program) listenAt(address string) {
	p.URL = "https://" + net.JoinHostPort(address, strconv.Itoa(publicPort))
	p.Local = "http://" + net.JoinHostPort(address, strconv.Itoa(localPort))
}

func (p *Program) host() string {
	host, _, _ := net.SplitHostPort(strings.TrimPrefix(p.URL, "https://"))
	return host
}

func (p *Program) DataFolder() string { return filepath.Join(p.Folder, "data") }

func (p *Program) LogFile() string { return filepath.Join(p.Folder, "stderr") }

func (p *Program) OutFile() string { return filepath.Join(p.Folder, "stdout") }

func (p *Program) Log() string {
	content, err := os.ReadFile(p.LogFile())
	p.lab.must(err)
	return string(content)
}

func (p *Program) Start() {
	p.lab.t.Helper()
	p.Launch()
	if !Until(startLimit, func() bool {
		_, err := p.Health()
		return err == nil || !p.Running()
	}) || !p.Running() {
		p.lab.t.Fatalf("%s does not start: %s", p.Name, p.Log())
	}
}

func (p *Program) Launch() {
	p.lab.t.Helper()
	command := exec.Command(p.command[0], p.command[1:]...)
	command.Env, command.Dir = p.environment, p.Folder
	command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	stdout, stderr := p.lab.appendTo(p.OutFile()), p.lab.appendTo(p.LogFile())
	defer stdout.Close()
	defer stderr.Close()
	command.Stdout, command.Stderr = stdout, stderr
	started := make(chan error)
	p.lab.starts <- func() { started <- command.Start() }
	p.lab.must(<-started)
	p.process, p.done = command, make(chan struct{})
	go func() { command.Wait(); close(p.done) }()
	for operation, pause := range p.schedule {
		go p.callEach(p.done, operation, pause)
	}
}

func (l *Lab) appendTo(path string) *os.File {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	l.must(err)
	return file
}

func (p *Program) callEach(done chan struct{}, operation string, pause time.Duration) {
	client := &http.Client{Timeout: callLimit, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	ticker := time.NewTicker(pause)
	defer ticker.Stop()
	for {
		if answer, err := client.Post(p.Local+operation, "", nil); err == nil {
			io.Copy(io.Discard, answer.Body)
			answer.Body.Close()
		}
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}

func (p *Program) WithoutSchedule() { p.schedule = nil }

func (p *Program) CallLocal(operation string) Answer {
	p.lab.t.Helper()
	return p.lab.Do(p.Local, Call{Method: http.MethodPost, Path: operation})
}

func (p *Program) Running() bool {
	if p.process == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (p *Program) Signal(signal os.Signal) {
	p.lab.t.Helper()
	p.lab.must(p.process.Process.Signal(signal))
}

func (p *Program) Stop() {
	p.lab.t.Helper()
	p.Signal(syscall.SIGTERM)
	if code := p.WaitEnd(stopLimit); code != 0 {
		p.lab.t.Errorf("%s ends with the code %d", p.Name, code)
	}
}

func (p *Program) Restart() {
	p.lab.t.Helper()
	p.Stop()
	p.Start()
}

func (p *Program) Kill() {
	p.lab.t.Helper()
	p.Signal(syscall.SIGKILL)
	p.WaitEnd(stopLimit)
}

func (p *Program) Pause() { p.Signal(syscall.SIGSTOP) }

func (p *Program) Continue() { p.Signal(syscall.SIGCONT) }

func (p *Program) WaitEnd(limit time.Duration) int {
	p.lab.t.Helper()
	select {
	case <-p.done:
	case <-time.After(limit):
		p.lab.t.Errorf("%s still runs after %s", p.Name, limit)
		p.process.Process.Kill()
		<-p.done
	}
	return p.process.ProcessState.ExitCode()
}

func (p *Program) end() {
	if p.process == nil {
		return
	}
	t := p.lab.t
	if p.Running() {
		p.process.Process.Kill()
		<-p.done
	} else if code := p.process.ProcessState.ExitCode(); code > 0 {
		t.Errorf("%s ended by itself with the code %d", p.Name, code)
	}
	log, _ := os.ReadFile(p.LogFile())
	for _, wrong := range []string{"A mistake in p2p.", "panic:", "fatal error:", "DATA RACE"} {
		if bytes.Contains(log, []byte(wrong)) {
			t.Errorf("the log of %s has %q:\n%s", p.Name, wrong, log)
		}
	}
	if t.Failed() {
		t.Logf("the end of the log of %s:\n%s", p.Name, lastLines(withoutHealthChecks(string(log))))
	}
}

func lastLines(text string) string {
	if len(text) <= toldAtTheEnd {
		return text
	}
	_, lines, _ := strings.Cut(text[len(text)-toldAtTheEnd-1:], "\n")
	return lines
}

func withoutHealthChecks(log string) string {
	var kept strings.Builder
	for line := range strings.Lines(log) {
		if !strings.Contains(line, `"operation":"check_health"`) {
			kept.WriteString(line)
		}
	}
	return kept.String()
}

func (p *Program) Health() (Health, error) {
	client := &http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()
	answer, err := client.Get(p.Local + "/health")
	if err != nil {
		return Health{}, err
	}
	defer answer.Body.Close()
	var health Health
	return health, json.NewDecoder(answer.Body).Decode(&health)
}

func (p *Program) WaitHealth(status string, problems ...string) {
	p.lab.t.Helper()
	var health Health
	var err error
	if !Until(startLimit, func() bool {
		health, err = p.Health()
		return err == nil && health.Status == status && !slices.ContainsFunc(problems, func(text string) bool {
			return !slices.Contains(health.Problems, text)
		})
	}) {
		p.lab.t.Fatalf("the health of %s is %+v (%v), wanted %s %s", p.Name, health, err, status, strings.Join(problems, " "))
	}
}

func (p *Program) Memory() (now, highest int64) {
	p.lab.t.Helper()
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", p.process.Process.Pid))
	p.lab.must(err)
	return kilobytes(status, "VmRSS:") << 10, kilobytes(status, "VmHWM:") << 10
}

func (p *Program) Shared() int64 {
	p.lab.t.Helper()
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", p.process.Process.Pid))
	p.lab.must(err)
	return kilobytes(status, "RssFile:") << 10
}

func (p *Program) Work() time.Duration {
	p.lab.t.Helper()
	const ticksEachSecond, userTime = 100, 11
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p.process.Process.Pid))
	p.lab.must(err)
	_, numbers, _ := strings.Cut(string(status), ") ")
	var user, system int64
	fmt.Sscan(strings.Join(strings.Fields(numbers)[userTime:userTime+2], " "), &user, &system)
	return time.Duration(user+system) * time.Second / ticksEachSecond
}

func FreeMemory() int64 {
	status, _ := os.ReadFile("/proc/meminfo")
	return kilobytes(status, "MemAvailable:") << 10
}

func kilobytes(status []byte, name string) int64 {
	_, rest, _ := bytes.Cut(status, []byte(name))
	var number int64
	fmt.Sscan(string(rest), &number)
	return number
}
