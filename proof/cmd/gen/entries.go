package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/contract"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/policies"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

const (
	projects     = 25
	members      = 40
	split        = 16
	questions    = 100_000
	canaries     = 2
	calendarLock = "lock_modifyevent"
	calendarPath = "locks/lock_modifyevent/allow"
)

var (
	mayModify = []string{"owner", "editor"}
	mayNot    = []string{"commenter", "viewer", "auditor", "guest"}
)

type calendar struct {
	organizations int
	states        int
	all           bool
	mark          string
}

type place struct{ organization, project, member int }

func (p place) names() (organization, project, user string) {
	return fmt.Sprintf("org-%04d", p.organization), fmt.Sprintf("project-%04d-%02d", p.organization, p.project),
		fmt.Sprintf("user-%04d-%03d", p.organization, (p.member*5+p.project)%200)
}

func (p place) number() int { return (p.organization*projects+p.project)*members + p.member }

func (c calendar) roles(p place, state int) []string {
	number := p.number()
	if number < canaries {
		return []string{[]string{"viewer", "editor"}[state>>number&1]}
	}
	if c.mark != "" {
		return append(calendar{all: c.all}.roles(p, state), c.mark)
	}
	if !c.all {
		state = 0
	}
	hash := rand.New(rand.NewPCG(1, uint64(number))).Uint64()
	roles := []string{mayNot[(int(hash>>8&3)+state)%len(mayNot)]}
	if hash&1 == 1 {
		roles = append(roles, mayModify[(int(hash>>16&1)+state)%len(mayModify)])
	}
	if hash>>24&1 == 1 {
		slices.Reverse(roles)
	}
	return roles
}

func (c calendar) allowed(p place) bool {
	return slices.ContainsFunc(c.roles(p, 0), func(role string) bool { return slices.Contains(mayModify, role) })
}

func (c calendar) each(from, step int, visit func(p place)) {
	for organization := from; organization < c.organizations; organization += step {
		for project := range projects {
			for member := range members {
				visit(place{organization, project, member})
			}
		}
	}
}

func (c calendar) apps() []question.App {
	return []question.App{newApp("app_web"), newApp("app_mobile"), newApp("app_sync"), newApp("app_stranger")}
}

func (c calendar) document(state int) bundle.Document {
	apps := c.apps()
	var entries []contract.Entry
	c.each(0, 1, func(p place) {
		organization, project, user := p.names()
		entries = append(entries, contract.Entry{Key: contract.Key{organization, project, user}, Value: written(c.roles(p, state))})
	})
	return bundle.Document{Apps: listed(apps), Locks: []bundle.DocumentLock{{
		Lock: calendarLock, HighestVersion: 1, CurrentVersion: 1, Associations: []string{"app_web", "app_mobile", "app_sync"},
		Versions: []bundle.DocumentVersion{{
			Version: 1, File: policies.Text("entries.star"), Contract: json.RawMessage(policies.Text("entries.contract.json")),
			Data: map[string][]contract.Entry{"roles": entries},
		}},
	}}}
}

func listed(apps []question.App) []bundle.App {
	var list []bundle.App
	for _, app := range apps {
		made := bundle.App{App: app.App}
		check(made.PassDigest.UnmarshalText([]byte(app.Digest)))
		list = append(list, made)
	}
	return list
}

func (c calendar) workload() workload {
	return workload{
		apps: c.apps(), document: c.document, states: c.states,
		questions: c.questions(), refused: c.refused(), canary: c.canary(), bundles: c.bundles(),
	}
}

func (c calendar) question(app string, p place) question.Question {
	organization, project, user := p.names()
	return question.Question{App: app, Lock: calendarLock, Caller: user, Allow: c.allowed(p),
		Facts: map[string]string{"organization": organization, "project": project, "event_project": project}}
}

func (c calendar) questions() []question.Question {
	r := rand.New(rand.NewPCG(2, 3))
	apps := []string{"app_web", "app_mobile", "app_sync"}
	pick := func(allow bool) (question.Question, place) {
		for {
			p := place{r.IntN(c.organizations), r.IntN(projects), r.IntN(members)}
			if p.number() >= canaries && c.allowed(p) == allow {
				return c.question(apps[r.IntN(len(apps))], p), p
			}
		}
	}
	list := make([]question.Question, questions)
	for i := range list {
		q, p := pick(i%2 == 0)
		if i%2 == 1 {
			switch i / 2 % 4 {
			case 0:
				q, p = pick(true)
				q.Facts["event_project"] = fmt.Sprintf("project-%04d-%02d", p.organization, (p.project+1)%projects)
			case 1:
				q, _ = pick(true)
				q.Caller = fmt.Sprintf("user-%04d-%03d", p.organization, 200+r.IntN(800))
			}
			q.Allow = false
		}
		list[i] = q
	}
	r.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	return list
}

func (c calendar) refused() []question.Question {
	var p place
	for p.member = canaries; !c.allowed(p); p.member++ {
	}
	stranger := c.question("app_stranger", p)
	unproven := c.question("app_nobody", p)
	stranger.Allow, unproven.Allow = false, false
	return []question.Question{stranger, unproven}
}

func (c calendar) canary() []question.Question {
	var list []question.Question
	if c.states == 1 {
		return nil
	}
	for number := range canaries {
		list = append(list, c.question("app_web", place{member: number}))
	}
	return list
}

func (c calendar) canaryOf(version int) []question.Question {
	list := c.canary()
	for i := range list {
		list[i].Version = version
	}
	return list
}

func (c calendar) nested(state, from, step int, value func(roles []string) any) func() object {
	return func() object {
		all := object{}
		c.each(from, step, func(p place) {
			organization, project, user := p.names()
			child(child(all, organization), project)[user] = value(c.roles(p, state))
		})
		return object{"roles": all}
	}
}

func child(parent object, name string) object {
	if parent[name] == nil {
		parent[name] = object{}
	}
	return parent[name].(object)
}

func (c calendar) flat() object {
	all := object{}
	c.each(0, 1, func(p place) {
		organization, project, user := p.names()
		all[organization+"/"+project+"/"+user] = c.roles(p, 0)
	})
	return object{"roles": all}
}

func asList(roles []string) any { return roles }

func asSet(roles []string) any {
	set := object{}
	for _, role := range roles {
		set[role] = true
	}
	return set
}

func (c calendar) bundles() []opaBundle {
	apps := c.apps()[:3]
	policy := opaBundle{
		roots: []string{"locks", "system"}, entrypoints: []string{calendarPath},
	}
	made := []opaBundle{proofBundle(c.apps(), map[string][]string{calendarLock: {apps[0].App, apps[1].App, apps[2].App}})}
	for _, layout := range []string{"list", "set", "flat"} {
		policy.name = "policy-" + layout
		made = append(made, proven(policy, policies.Text("entries_"+layout+".rego"), associated, proofOfLock)...)
	}
	roots := []string{"roles"}
	if c.states == 1 {
		return append(made,
			opaBundle{name: "data-list", roots: roots, data: c.nested(0, 0, 1, asList)},
			opaBundle{name: "data-set", roots: roots, data: c.nested(0, 0, 1, asSet)},
			opaBundle{name: "data-flat", roots: roots, data: c.flat})
	}
	for state := range c.states {
		made = append(made,
			opaBundle{name: "data-list", state: state, roots: roots, data: c.nested(state, 0, 1, asList)},
			opaBundle{name: "data-set", state: state, roots: roots, data: c.nested(state, 0, 1, asSet)})
		for part := range split {
			if state > 0 && part > 0 && !c.all {
				continue
			}
			made = append(made, opaBundle{name: fmt.Sprintf("part-%02d", part), state: state, roots: c.owned(part), data: c.nested(state, part, split, asSet)})
		}
	}
	return made
}

func (c calendar) owned(part int) []string {
	var roots []string
	for organization := part; organization < c.organizations; organization += split {
		roots = append(roots, fmt.Sprintf("roles/org-%04d", organization))
	}
	return roots
}
