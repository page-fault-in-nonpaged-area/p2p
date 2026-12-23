package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/template"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/policies"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

type blanks struct {
	First, Last, Rules string
}

const (
	passInInput  = "\tdata.apps[input.app] == crypto.sha256(input.pass)\n"
	associated   = "\tdata.associations.lock_modifyevent[input.app]\n"
	associatedOf = "\tdata.associations[input.lock][input.app]\n"
	proofOfLock  = "\t[\"v1\", \"data\", \"locks\", lock, \"allow\"] = input.path\n\tdata.associations[lock][input.body.input.app]\n"
	proofOfInput = "\tinput.path == [\"v1\", \"data\", \"locks\", \"allow\"]\n\tdata.associations[input.body.input.lock][input.body.input.app]\n"
	authorize    = `package system.authz

default allow := false

allow if input.path == ["health"]

allow if {
	input.method == "POST"
%s	data.apps[input.body.input.app] == crypto.sha256(input.identity)
}
`
)

func fill(text string, content blanks) string {
	var filled strings.Builder
	check(template.Must(template.New("policy").Parse(text)).Execute(&filled, content))
	return filled.String()
}

func proven(b opaBundle, rego, association, authorization string) []opaBundle {
	mask := policies.Text("proof_mask.rego")
	with := func(name string, content blanks, file, text string) opaBundle {
		made := b
		made.name += name
		made.policies = map[string]string{"policy.rego": fill(rego, content), file: text}
		made.entrypoints = append(slices.Clone(b.entrypoints), "system/"+strings.TrimSuffix(file, ".rego"))
		return made
	}
	return []opaBundle{
		with("-first", blanks{First: passInInput + association}, "log/mask.rego", mask),
		with("-last", blanks{First: association, Last: passInInput}, "log/mask.rego", mask),
		with("-authz", blanks{}, "authz/allow.rego", fmt.Sprintf(authorize, authorization)),
	}
}

func proofBundle(apps []question.App, associations map[string][]string) opaBundle {
	digests, locks := object{}, object{}
	for _, app := range apps {
		digests[app.App] = app.Digest
	}
	for _, lock := range slices.Sorted(maps.Keys(associations)) {
		users := object{}
		for _, app := range associations[lock] {
			users[app] = true
		}
		locks[lock] = users
	}
	return opaBundle{name: "proof", roots: []string{"apps", "associations"}, data: func() object { return object{"apps": digests, "associations": locks} }}
}
