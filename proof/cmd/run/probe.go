package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/credential"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/tally"
)

const (
	changeEvery = 5 * time.Second
	probeEvery  = 50 * time.Millisecond
	oneSecond   = time.Second
)

type probe struct {
	lab    *lab
	setup  setup
	passes map[string]string
	tally  tally.Tally
}

func (p *probe) ask(q question.Question) (output any) { return p.askWith(q, p.passes[q.App]) }

func (p *probe) askWith(q question.Question, pass string) (output any) {
	call := p.setup.form().Call(q, pass)
	request, err := http.NewRequest(http.MethodPost, "https://"+address+call.Path, bytes.NewReader(call.Body))
	must(err)
	request.Header.Set("Content-Type", "application/json")
	if call.Pass != "" {
		request.Header.Set("Authorization", "Bearer "+call.Pass)
	}
	reply, err := p.lab.client.Do(request)
	must(err)
	defer reply.Body.Close()
	raw, err := io.ReadAll(reply.Body)
	must(err)
	var answer struct {
		ID     string `json:"decision_id"`
		Output any    `json:"output"`
		Result any    `json:"result"`
	}
	must(json.Unmarshal(raw, &answer))
	if answer.ID != "" {
		p.tally.Add([]byte(answer.ID))
	}
	if p.setup.System == question.Node {
		return answer.Output
	}
	return answer.Result
}

func (p *probe) refusals(list []question.Question) (wrong []string) {
	for _, q := range list {
		if output := p.ask(q); output == true {
			wrong = append(wrong, fmt.Sprintf("the app %s got true", q.App))
		}
	}
	return wrong
}

func (p *probe) forgeries(questions []question.Question) (wrong []string) {
	allowed := questions[slices.IndexFunc(questions, func(q question.Question) bool { return q.Allow })]
	if p.ask(allowed) != true {
		wrong = append(wrong, "an allowed question with the right pass did not get true")
	}
	unknown, err := credential.New(credential.AppSecret, sha256.Sum256([]byte("nobody"))).Derive(credential.AppPass)
	must(err)
	for name, pass := range map[string]string{"of another app": p.passes["app_stranger"], "that nobody has": unknown.Reveal(), "with a wrong form": "wrong"} {
		if p.askWith(allowed, pass) == true {
			wrong = append(wrong, "an allowed question with a pass "+name+" got true")
		}
	}
	return wrong
}

func (p *probe) state(canary []question.Question) int {
	state := 0
	for bit, q := range canary {
		if p.ask(q) == true {
			state |= 1 << bit
		}
	}
	return state
}

type changes struct {
	Published int       `json:"published"`
	Seen      int       `json:"seen"`
	Delays    []float64 `json:"delays_s"`
}

func (p *probe) change(ctx context.Context, check string, canary []question.Question) *changes {
	made, published, states := &changes{}, time.Now(), 1<<len(canary)
	seen, next := 0, 1
	ticks, changing := time.NewTicker(probeEvery), time.NewTicker(changeEvery)
	defer ticks.Stop()
	defer changing.Stop()
	for {
		select {
		case <-ctx.Done():
			return made
		case <-changing.C:
			p.lab.publish(p.setup, check, next)
			published, next = time.Now(), (next+1)%states
			made.Published++
		case <-ticks.C:
			if state := p.state(canary); state != seen && state == p.state(canary) {
				seen = state
				made.Seen++
				made.Delays = append(made.Delays, time.Since(published).Seconds())
			}
		}
	}
}

func (l *lab) schedule(ctx context.Context, operation string) {
	client := &http.Client{Timeout: 10 * time.Second}
	ticks := time.NewTicker(oneSecond)
	defer ticks.Stop()
	for {
		answer, err := client.Post("http://"+localAddress+operation, "", nil)
		if err == nil {
			answer.Body.Close()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticks.C:
		}
	}
}
