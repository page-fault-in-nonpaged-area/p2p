package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

const (
	lockCount = 10_000
	appCount  = 100
	tenants   = 997
	lockFacts = `FACTS = {
    "organization": {"type": "text", "required": True},
    "role": {"type": "text", "required": True},
    "area": {"type": "text", "required": True},
}
`
	allowLock = `
default allow := false

allow if {
{{.First}}%s{{.Last}}}
`
)

type lockPolicy struct {
	id, app, second     string
	kind                int
	organization, owner string
	role, other, area   string
}

func lockAt(i int) lockPolicy {
	return lockPolicy{
		id: fmt.Sprintf("lock_l%05d", i), app: appAt(i), second: appAt(i + 1), kind: i % 4,
		organization: fmt.Sprintf("org-%03d", i%tenants), owner: fmt.Sprintf("user-%05d", i),
		role: fmt.Sprintf("role-%d", i%7), other: fmt.Sprintf("role-%d", (i+3)%7), area: fmt.Sprintf("area-%02d", i%31),
	}
}

func appAt(i int) string { return fmt.Sprintf("app_a%03d", i%appCount) }

func (l lockPolicy) allows(q question.Question) bool {
	if q.Facts["organization"] != l.organization {
		return false
	}
	role := q.Facts["role"]
	switch l.kind {
	case 0:
		return role == l.role
	case 1:
		return role == l.role || role == l.other
	case 2:
		return role == l.role && q.Facts["area"] == l.area
	}
	return q.Caller == l.owner || role == "admin"
}

func (l lockPolicy) starlark() string {
	rule := map[int]string{
		0: fmt.Sprintf(`input.facts["role"] == %q`, l.role),
		1: fmt.Sprintf(`input.facts["role"] in (%q, %q)`, l.role, l.other),
		2: fmt.Sprintf(`input.facts["role"] == %q and input.facts["area"] == %q`, l.role, l.area),
		3: fmt.Sprintf(`(input.caller == %q or input.facts["role"] == "admin")`, l.owner),
	}[l.kind]
	return fmt.Sprintf("%s\ndef evaluate(input, data):\n    return input.facts[\"organization\"] == %q and %s\n", lockFacts, l.organization, rule)
}

func (l lockPolicy) rego(name, more string) string {
	bodies := map[int][]string{
		0: {fmt.Sprintf(`input.role == %q`, l.role)},
		1: {fmt.Sprintf(`input.role in {%q, %q}`, l.role, l.other)},
		2: {fmt.Sprintf("input.role == %q\n\tinput.area == %q", l.role, l.area)},
		3: {fmt.Sprintf(`input.caller == %q`, l.owner), `input.role == "admin"`},
	}[l.kind]
	var text strings.Builder
	for _, body := range bodies {
		fmt.Fprintf(&text, "\n%s if {\n%s\tinput.organization == %q\n\t%s\n}\n", name, more, l.organization, body)
	}
	return text.String()
}

func locks() workload {
	apps, everyone := []question.App{newApp("app_stranger")}, map[string][]string{}
	for i := range appCount {
		apps = append(apps, newApp(appAt(i)))
	}
	document := bundle.Document{Apps: listed(apps)}
	for i := range lockCount {
		lock := lockAt(i)
		everyone[lock.id] = []string{lock.app, lock.second}
		document.Locks = append(document.Locks, bundle.DocumentLock{
			Lock: lock.id, HighestVersion: 1, CurrentVersion: 1, Associations: everyone[lock.id],
			Versions: []bundle.DocumentVersion{{Version: 1, File: lock.starlark(), Contract: json.RawMessage("{}")}},
		})
	}
	stranger, unproven := lockQuestion(rand.New(rand.NewPCG(7, 8)), 3, true), lockQuestion(rand.New(rand.NewPCG(7, 8)), 3, true)
	stranger.App, stranger.Allow = "app_stranger", false
	unproven.App, unproven.Allow = "app_nobody", false
	return workload{
		apps: apps, document: func(int) bundle.Document { return document }, states: 1,
		questions: lockQuestions(), refused: []question.Question{stranger, unproven}, bundles: append(lockBundles(), proofBundle(apps, everyone)),
	}
}

func lockQuestion(r *rand.Rand, i int, allow bool) question.Question {
	lock := lockAt(i)
	q := question.Question{App: []string{lock.app, lock.second}[r.IntN(2)], Lock: lock.id, Caller: fmt.Sprintf("user-%05d", lockCount+r.IntN(lockCount)),
		Facts: map[string]string{"organization": lock.organization, "role": lock.role, "area": lock.area}}
	switch {
	case lock.kind == 1 && r.IntN(2) == 0:
		q.Facts["role"] = lock.other
	case lock.kind == 3 && r.IntN(2) == 0:
		q.Facts["role"] = "admin"
	case lock.kind == 3:
		q.Caller = lock.owner
	}
	if !allow {
		switch r.IntN(2) {
		case 0:
			q.Facts["organization"] = lockAt(i + 1).organization
		case 1:
			q.Facts["role"], q.Caller = "guest", "user-unknown"
		}
	}
	q.Allow = lock.allows(q)
	return q
}

func lockQuestions() []question.Question {
	r := rand.New(rand.NewPCG(5, 6))
	list := make([]question.Question, questions)
	for i := range list {
		list[i] = lockQuestion(r, r.IntN(lockCount), r.IntN(2) == 0)
	}
	return list
}

func lockBundles() []opaBundle {
	single := opaBundle{name: "policy-single", roots: []string{"locks", "system"}, entrypoints: []string{"locks/allow"}}
	var rules strings.Builder
	for i := range lockCount {
		lock := lockAt(i)
		rules.WriteString(lock.rego("granted", fmt.Sprintf("\tinput.lock == %q\n", lock.id)))
	}
	text := "package locks\n" + allowLock + rules.String()
	made := proven(single, fmt.Sprintf(text, "\tgranted\n"), associatedOf, proofOfInput)

	router := single
	router.name, router.roots, router.entrypoints = "policy-router", []string{"locks", "system", "policies"}, nil
	for _, b := range proven(router, "package locks\n"+fmt.Sprintf(allowLock, "\tdata.policies[input.lock].granted\n"), associatedOf, proofOfInput) {
		b.entrypoints = nil
		for i := range lockCount {
			lock := lockAt(i)
			b.policies["policies/"+lock.id+".rego"] = "package policies." + lock.id + "\n" + lock.rego("granted", "")
		}
		made = append(made, b)
	}
	return made
}
