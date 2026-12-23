package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/policies"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

const ruleCount = 1000

type rule struct{ caller, organization, role string }

func ruleAt(i int) rule {
	return rule{fmt.Sprintf("user-%04d", i), fmt.Sprintf("org-%02d", i%50), fmt.Sprintf("role-%d", i%7)}
}

func rules() workload {
	apps := []question.App{newApp("app_web"), newApp("app_stranger")}
	var loop, table, rego strings.Builder
	for i := range ruleCount {
		r := ruleAt(i)
		fmt.Fprintf(&loop, "    (%q, %q, %q),\n", r.caller, r.organization, r.role)
		fmt.Fprintf(&table, "    %q: (%q, %q),\n", r.caller, r.organization, r.role)
		fmt.Fprintf(&rego, "\ngranted if {\n\tinput.caller == %q\n\tinput.organization == %q\n\tinput.role == %q\n}\n", r.caller, r.organization, r.role)
	}
	users := map[string][]string{"lock_rulesloop": {"app_web"}, "lock_rulestable": {"app_web"}}
	document := bundle.Document{Apps: listed(apps)}
	for lock, file := range map[string]string{
		"lock_rulesloop":  fill(policies.Text("rules_loop.star"), blanks{Rules: loop.String()}),
		"lock_rulestable": fill(policies.Text("rules_table.star"), blanks{Rules: table.String()}),
	} {
		document.Locks = append(document.Locks, bundle.DocumentLock{Lock: lock, HighestVersion: 1, CurrentVersion: 1, Associations: users[lock],
			Versions: []bundle.DocumentVersion{{Version: 1, File: file, Contract: json.RawMessage("{}")}}})
	}
	policy := opaBundle{name: "policy", roots: []string{"locks", "system"}, entrypoints: []string{"locks/allow"}}
	text := "package locks\n" + allowLock + rego.String()
	return workload{
		apps: apps, document: func(int) bundle.Document { return document }, states: 1,
		questions: ruleQuestions(), bundles: append(proven(policy, fmt.Sprintf(text, "\tgranted\n"), associatedOf, proofOfInput), proofBundle(apps, users)),
	}
}

func ruleQuestions() []question.Question {
	r := rand.New(rand.NewPCG(9, 10))
	list := make([]question.Question, questions)
	for i := range list {
		n := r.IntN(ruleCount)
		picked := ruleAt(n)
		q := question.Question{App: "app_web", Lock: "lock_rulesloop", Caller: picked.caller, Allow: r.IntN(2) == 0,
			Facts: map[string]string{"organization": picked.organization, "role": picked.role}}
		if !q.Allow {
			switch r.IntN(3) {
			case 0:
				q.Facts["organization"] = ruleAt(n + 1).organization
			case 1:
				q.Facts["role"] = ruleAt(n + 1).role
			case 2:
				q.Caller = "user-unknown"
			}
		}
		list[i] = q
	}
	return list
}
