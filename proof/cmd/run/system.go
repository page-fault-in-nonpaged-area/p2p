package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

const (
	address      = "127.0.0.1:28443"
	localAddress = "127.0.0.1:28081"
	storageAt    = "127.0.0.1:28000"
	receiverAt   = "127.0.0.1:28100"
	container    = "p2p-speed-system"
	image        = "alpine:3.23"
	startLimit   = 90 * time.Second
)

type setup struct {
	Name          string            `json:"name"`
	System        string            `json:"system"`
	Bundles       []string          `json:"bundles,omitempty"`
	Path          string            `json:"path,omitempty"`
	LockInInput   bool              `json:"lock_in_input,omitempty"`
	Lock          string            `json:"lock,omitempty"`
	Authorize     bool              `json:"authorize,omitempty"`
	ReadOptimized bool              `json:"read_optimized,omitempty"`
	Reporting     string            `json:"reporting,omitempty"`
	Limits        map[string]string `json:"limits,omitempty"`
	Environment   []string          `json:"environment,omitempty"`
	Program       string            `json:"program,omitempty"`
	Arguments     []string          `json:"arguments,omitempty"`
}

func (s setup) form() question.Form {
	return question.Form{System: s.System, Path: s.Path, LockInInput: s.LockInInput, PassInHeader: s.Authorize, Lock: s.Lock}
}

func (l *lab) settings(s setup, check string) (file, text string) {
	if s.System == question.Node {
		return "p2p-d.yml", l.nodeSettings(check, s.Limits)
	}
	return "opa.yml", l.opaSettings(check, s)
}

func (s setup) command() []string {
	if s.System == question.Node {
		return []string{"/bin/speed/" + s.program("p2p-d"), "--config", "/settings/p2p-d.yml"}
	}
	arguments := []string{"/bin/speed/" + s.program("opa"), "run", "--server", "--addr", address, "--config-file", "/settings/opa.yml",
		"--tls-cert-file", "/keys/server.crt", "--tls-private-key-file", "/keys/server.key",
		"--log-level", "error", "--skip-version-check", "--shutdown-grace-period", "60"}
	if s.Authorize {
		arguments = append(arguments, "--authentication=token", "--authorization=basic")
	}
	if s.ReadOptimized {
		arguments = append(arguments, "--optimize-store-for-read-speed")
	}
	return append(arguments, s.Arguments...)
}

func (s setup) program(usual string) string {
	if s.Program != "" {
		return s.Program
	}
	return usual
}

type running struct {
	id      string
	group   string
	setup   setup
	data    string
	highest float64
}

func (l *lab) start(s setup, check string) *running {
	folder := filepath.Join(l.work, "run")
	must(os.RemoveAll(folder))
	must(os.MkdirAll(filepath.Join(folder, "data"), 0o700))
	file, text := l.settings(s, check)
	must(os.WriteFile(filepath.Join(folder, file), []byte(text), 0o644))
	arguments := []string{"run", "--detach", "--name", container, "--network", "host", "--cpuset-cpus", l.serverCPUs,
		"--memory", l.memory, "--memory-swap", l.memory, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		"--volume", l.bin + ":/bin/speed:ro", "--volume", l.keys() + ":/keys:ro", "--volume", folder + ":/settings:ro",
		"--volume", filepath.Join(folder, "data") + ":/data", "--volume", l.work + ":/work:ro",
		"--env", "SSL_CERT_FILE=/keys/ca.crt", "--env", "AWS_ACCESS_KEY_ID=speed", "--env", "AWS_SECRET_ACCESS_KEY=speed", "--env", "AWS_REGION=auto"}
	for _, variable := range s.Environment {
		arguments = append(arguments, "--env", variable)
	}
	id := docker(append(append(arguments, image), s.command()...)...)
	r := &running{id: id, group: groupOf(id), setup: s, data: filepath.Join(folder, "data")}
	for began := time.Now(); !l.ready(s); time.Sleep(50 * time.Millisecond) {
		r.highest = max(r.highest, r.memory())
		if time.Since(began) > startLimit || docker("inspect", "--format", "{{.State.Running}}", container) != "true" {
			must(fmt.Errorf("%s does not get ready:\n%s", s.Name, docker("logs", "--tail", "20", container)))
		}
	}
	return r
}

func (l *lab) ready(s setup) bool {
	url := "https://" + address + "/health"
	if s.System == question.OPA {
		url += "?bundles&plugins"
	}
	answer, err := l.client.Get(url)
	if err != nil {
		return false
	}
	answer.Body.Close()
	return answer.StatusCode == http.StatusOK
}

func (r *running) stop() (seconds float64, log string) {
	began := time.Now()
	docker("stop", "--time", "60", container)
	seconds = time.Since(began).Seconds()
	log = docker("logs", "--tail", "20", container)
	docker("rm", "--force", container)
	return seconds, log
}

func docker(arguments ...string) string {
	out, err := exec.Command("sudo", append([]string{"-n", "docker"}, arguments...)...).CombinedOutput()
	if err != nil {
		must(fmt.Errorf("docker %s: %w\n%s", arguments[0], err, out))
	}
	return strings.TrimSpace(string(out))
}

func removeLeftovers() {
	if docker("ps", "--all", "--quiet", "--filter", "name=^"+container+"$") != "" {
		docker("rm", "--force", container)
	}
}
