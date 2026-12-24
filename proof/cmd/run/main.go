package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/tally"
)

type lab struct {
	work, bin      string
	serverCPUs     string
	loadCPUs       string
	helperCPUs     string
	memory         string
	threads        int
	connections    int
	maxForeign     float64
	client         *http.Client
	series         time.Time
	helpers        map[string]int
	uploaded       map[string]bool
	out            *json.Encoder
	repeatsOfAVoid int
}

func main() {
	runtime.LockOSThread()
	l := &lab{series: time.Now(), helpers: map[string]int{"run": os.Getpid()}, uploaded: map[string]bool{}}
	plan := flag.String("plan", "short", "once, short, full, memory, or the path of a plan")
	systems := flag.String("systems", "opa,node,node-loop,opa-again", "the systems of each round, in this order at first")
	setups := flag.String("setups", "opa/setups.json", "the setup of each system for each check")
	checks := flag.String("checks", "", "only these checks of the plan, such as entries-100k,memory")
	out := flag.String("out", "results.jsonl", "where each run adds its line")
	flag.StringVar(&l.work, "work", "work", "")
	flag.StringVar(&l.bin, "bin", "bin", "")
	flag.StringVar(&l.serverCPUs, "server-cpus", "0-3", "")
	flag.StringVar(&l.loadCPUs, "load-cpus", "4-9", "")
	flag.StringVar(&l.helperCPUs, "helper-cpus", "10-11", "for the receiver, the storage, and this program")
	flag.StringVar(&l.memory, "memory", "7g", "the most memory that the container of a system gets")
	flag.IntVar(&l.threads, "threads", 6, "")
	flag.IntVar(&l.connections, "connections", 60, "")
	flag.Float64Var(&l.maxForeign, "max-foreign", 1, "a run is void if other work uses more processors than this")
	flag.IntVar(&l.repeatsOfAVoid, "repeats", 5, "how often a void run is repeated")
	flag.Parse()
	l.work, l.bin = absolute(l.work), absolute(l.bin)
	file, err := os.OpenFile(*out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	must(err)
	l.out = json.NewEncoder(file)
	defer removeLeftovers()
	go stopOnSignal()
	l.open()
	todo := readPlan(*plan)
	if *checks != "" {
		todo.Checks = strings.Split(*checks, ",")
	}
	l.follow(todo, readSetups(*setups), strings.Split(*systems, ","))
}

func (l *lab) open() {
	removeLeftovers()
	pem, err := os.ReadFile(filepath.Join(l.keys(), "ca.crt"))
	must(err)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	l.client = &http.Client{Timeout: time.Minute, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}, MaxIdleConnsPerHost: uploads}}
	l.helper("storage", storageAt, "/")
	l.helper("receiver", receiverAt, "/report")
}

func (l *lab) helper(name, address, path string) {
	command := exec.Command("taskset", "--cpu-list", l.helperCPUs, filepath.Join(l.bin, name), "-listen", address,
		"-certificate", filepath.Join(l.keys(), "server.crt"), "-key", filepath.Join(l.keys(), "server.key"))
	command.Stderr = os.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	must(command.Start())
	l.helpers[name] = command.Process.Pid
	for range 100 {
		if answer, err := l.client.Get("https://" + address + path); err == nil {
			answer.Body.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	must(fmt.Errorf("%s does not answer", name))
}

func stopOnSignal() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	<-signals
	removeLeftovers()
	os.Exit(1)
}

func (l *lab) report(reset bool) tally.Report {
	answer, err := l.client.Get(fmt.Sprintf("https://%s/report?reset=%t", receiverAt, reset))
	must(err)
	defer answer.Body.Close()
	var report tally.Report
	must(json.NewDecoder(answer.Body).Decode(&report))
	return report
}

func absolute(path string) string {
	path, err := filepath.Abs(path)
	must(err)
	return path
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func note(format string, values ...any) { log.Printf(format, values...) }
