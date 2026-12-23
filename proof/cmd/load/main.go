package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/tally"
)

type prepared struct {
	wire []byte
	want []string
}

type Phase struct {
	Name    string        `json:"name"`
	Rate    float64       `json:"rate"`
	Seconds float64       `json:"seconds"`
	Pause   time.Duration `json:"pause"`
	Once    bool          `json:"once"`
}

func main() {
	var form question.Form
	folder := flag.String("workload", "", "the folder with the questions")
	address := flag.String("address", "127.0.0.1:8443", "")
	authority := flag.String("authority", "", "the certificate of the authority")
	threads := flag.Int("threads", 6, "")
	connections := flag.Int("connections", 60, "in all threads together")
	formText := flag.String("form", "", "how to ask, as JSON")
	phasesText := flag.String("phases", "", "what to do, as JSON")
	flag.Parse()
	check(json.Unmarshal([]byte(*formText), &form))
	var phases []Phase
	check(json.Unmarshal([]byte(*phasesText), &phases))
	list := prepare(*folder, form)
	settings := &tls.Config{RootCAs: x509.NewCertPool(), ServerName: "127.0.0.1", MinVersion: tls.VersionTLS13}
	pem, err := os.ReadFile(*authority)
	check(err)
	settings.RootCAs.AppendCertsFromPEM(pem)
	debug.SetGCPercent(400)
	runtime.GOMAXPROCS(*threads + 1)
	workers := make([]*worker, *threads)
	for i := range workers {
		workers[i] = newWorker(i, *threads, *connections / *threads, *address, settings, list)
	}
	out := json.NewEncoder(os.Stdout)
	for _, phase := range phases {
		time.Sleep(phase.Pause)
		runtime.GC()
		check(out.Encode(map[string]string{"begins": phase.Name}))
		check(out.Encode(run(workers, phase)))
	}
	var sum tally.Tally
	for _, w := range workers {
		sum.Join(w.tally)
	}
	check(out.Encode(map[string]any{"asked": sum}))
}

func prepare(folder string, form question.Form) []prepared {
	questions, err := question.Read(folder, question.QuestionsFile)
	check(err)
	passes, err := question.ReadPasses(folder)
	check(err)
	list := make([]prepared, len(questions))
	for i, q := range questions {
		call := form.Call(q, passes[q.App])
		list[i] = prepared{wire: call.Wire(), want: strings.Split(call.Want, "*")}
	}
	return list
}

func run(workers []*worker, phase Phase) Result {
	start := now() + int64(5*time.Millisecond)
	end, quota := start+int64(phase.Seconds*1e9), 0
	if phase.Once {
		quota = (len(workers[0].list) + len(workers) - 1) / len(workers)
	}
	var group sync.WaitGroup
	for _, w := range workers {
		group.Go(func() {
			runtime.LockOSThread()
			w.run(start, end, phase.Rate, quota)
		})
	}
	group.Wait()
	return summary(workers, phase)
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
