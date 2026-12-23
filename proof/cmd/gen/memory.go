package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/contract"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/policies"
)

const (
	smallVersions = 2
	largeVersions = 3
	tableRows     = 51
	smallEntries  = 14
	smallContract = `{"members":{"description":"The level of each member.","key":["member"],"value":{"type":"object","fields":{"level":{"type":"number"},"team":{"type":"text"}}}}}`
	smallStarlark = `FACTS = {"action": {"type": "text", "required": True}}
DATA = ["members"]
NEEDED = {
%s}

def evaluate(input, data):
    member = data["members"].get((input.caller,))
    if member == None:
        return False
    needed = NEEDED.get(input.facts["action"])
    return needed != None and member["level"] >= needed
`
	smallRego = `package policies.%s.v%d

needed := {
%s}

granted if data.members.%s.v%d[input.caller].level >= needed[input.action]
`
)

func memory() workload {
	c := calendar{organizations: 100, states: states, all: true}
	apps := c.apps()
	rego, members := map[string]string{}, object{}
	associations := map[string][]string{calendarLock: {"app_web", "app_mobile", "app_sync"}}
	var small []bundle.DocumentLock
	for i := range lockCount {
		id := fmt.Sprintf("lock_l%05d", i)
		associations[id] = []string{"app_web"}
		lock := bundle.DocumentLock{Lock: id, HighestVersion: smallVersions, CurrentVersion: 1, Associations: associations[id]}
		levels := object{}
		for version := 1; version <= smallVersions; version++ {
			var rows strings.Builder
			for row := range tableRows {
				fmt.Fprintf(&rows, "    \"calendar/%05d/%d/action-%02d\": %d,\n", i, version, row, (i+row*version)%9+1)
			}
			entries, table := smallMembers(i, version)
			levels[fmt.Sprintf("v%d", version)] = table
			rego[fmt.Sprintf("policies/%s-v%d.rego", id, version)] = fmt.Sprintf(smallRego, id, version, rows.String(), id, version)
			lock.Versions = append(lock.Versions, bundle.DocumentVersion{Version: int64(version), File: fmt.Sprintf(smallStarlark, rows.String()),
				Contract: json.RawMessage(smallContract), Data: map[string][]contract.Entry{"members": entries}})
		}
		members[id] = levels
		small = append(small, lock)
	}
	document := func(state int) bundle.Document {
		made := c.document(0)
		large := &made.Locks[0]
		for version := 2; version <= largeVersions; version++ {
			other := large.Versions[0]
			other.Version = int64(version)
			other.Data = c.marked(version).document(0).Locks[0].Versions[0].Data
			if version == largeVersions {
				other.Data = c.marked(version).document(state).Locks[0].Versions[0].Data
			}
			large.Versions = append(large.Versions, other)
		}
		large.HighestVersion = largeVersions
		made.Locks = append(made.Locks, small...)
		return made
	}
	return workload{
		apps: apps, document: document, states: states,
		questions: c.questions(), refused: c.refused(), canary: c.canaryOf(largeVersions), bundles: memoryBundles(c, rego, members, proofBundle(apps, associations)),
	}
}

func (c calendar) marked(version int) calendar {
	c.mark = fmt.Sprintf("version-%d", version)
	return c
}

func smallMembers(lock, version int) ([]contract.Entry, object) {
	var entries []contract.Entry
	table := object{}
	for i := range smallEntries {
		user := fmt.Sprintf("user-%05d-%d-%02d", lock, version, i)
		value := object{"level": (lock + i) % 9, "team": fmt.Sprintf("team-%05d", lock+i)}
		entries = append(entries, contract.Entry{Key: contract.Key{user}, Value: written(value)})
		table[user] = value
	}
	return entries, table
}

func memoryBundles(c calendar, rego map[string]string, members object, proof opaBundle) []opaBundle {
	rego["mask.rego"] = policies.Text("proof_mask.rego")
	rego["policy.rego"] = fill(policies.Text("entries_set.rego"), blanks{First: passInInput + associated})
	for version := 2; version <= largeVersions; version++ {
		text := strings.ReplaceAll(rego["policy.rego"], "data.roles[", fmt.Sprintf("data.roles_v%d[", version))
		rego[fmt.Sprintf("policy-v%d.rego", version)] = strings.Replace(text, "locks."+calendarLock, fmt.Sprintf("locks.%s_v%d", calendarLock, version), 1)
	}
	made := []opaBundle{
		proof,
		{name: "policy", roots: []string{"locks", "system", "policies"}, policies: rego},
		{name: "members", roots: []string{"members"}, data: func() object { return object{"members": members} }},
		{name: "version-1", roots: []string{"roles"}, data: c.nested(0, 0, 1, asSet)},
		{name: "version-2", roots: []string{"roles_v2"}, data: renamed(c.marked(2).nested(0, 0, 1, asSet), "roles_v2")},
	}
	for state := range states {
		made = append(made, opaBundle{name: "version-3", state: state, roots: []string{"roles_v3"}, data: renamed(c.marked(largeVersions).nested(state, 0, 1, asSet), "roles_v3")})
	}
	return made
}

func renamed(data func() object, name string) func() object {
	return func() object { return object{name: data()["roles"]} }
}
