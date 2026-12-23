package faults

import "fmt"

const (
	noContract   = `{}`
	mainContract = `{
"mark":{"description":"The number of the bundle.","key":["name"],"value":{"type":"number"}},
"roles":{"description":"Who has which role.","key":["project","user"],"value":{"type":"object","fields":{"role":{"type":"text"},"number":{"type":"number"}}}}}`

	mainPolicy = `FACTS = {"project": {"type": "text", "required": True}}
DATA = ["mark", "roles"]
STAMP = %d

def evaluate(input, data):
    own = data["roles"].get((input.facts["project"], input.caller))
    if own != None:
        own = [own["role"], own["number"]]
    return [STAMP, data["mark"][("number",)], data["roles"][("last", "last")]["number"], own]
`

	slowPolicy = `FACTS = {"project": {"type": "text", "required": True}, "turns": {"type": "number", "required": False}}
DATA = ["mark", "roles"]

def evaluate(input, data):
    before = data["mark"][("number",)]
    sum = 0
    for i in range(input.facts.get("turns", %d)):
        sum += i
    return [before, data["roles"][("last", "last")]["number"], data["mark"][("number",)]]
`

	meanPolicy = `FACTS = {"project": {"type": "text", "required": True}}

def evaluate(input, data):
    if input.caller == "loop":
        for i in range(1000000000):
            pass
    if input.caller == "text":
        return len("a" * 500000000)
    if input.caller == "number":
        x = 3
        for i in range(40):
            x = x * x
        return x > 0
    if input.caller == "list":
        x = ["a"]
        for i in range(40):
            x += x
        return len(x)
    if input.caller == "shift":
        return (1 << 500) * (1 << 500) == "a" * (1 << 40)
    return [0] * 300000000
`

	mainRego = `package locks.%s

stamp := %d

default own := null

own := [entry.role, entry.number] if entry := data.roles[input.project][input.caller]

answer := [stamp, data.mark.number, data.roles.last.last.number, own] if {
	data.associations[%q][input.app]
	data.apps[input.app] == crypto.sha256(input.pass)
}
`

	slowRego = `package locks.lock_slow

answer := [before, data.roles.last.last.number, data.mark.number] if {
	before := data.mark.number
	sum([x | some x in numbers.range(1, %d)]) > 0
	data.apps[input.app] == crypto.sha256(input.pass)
}
`

	meanRego = `package locks.lock_mean

turns := {"loop": 45000, "text": 1, "number": 1, "list": 1000, "shift": 1, "wide": 1}

answer := count([x | some x in numbers.range(1, turns[input.caller])])
`

	maskRego = `package system.log

mask contains "/input/pass"
`
)

const (
	slowTurns      = 150000
	slowTurnsOfOPA = 60000
)

var meanCallers = []string{"loop", "text", "number", "list", "shift", "wide"}

func policyOf(stamp int64) string { return fmt.Sprintf(mainPolicy, stamp) }
