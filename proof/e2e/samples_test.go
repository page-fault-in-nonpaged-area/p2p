package e2e

import (
	"fmt"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	rolesContract = `{"roles": {"description": "Who has which role.", "key": ["organization", "user"], "value": {"type": "list", "items": {"type": "text"}}}}`
	noContract    = `{}`
)

var (
	admins   = rolesPolicy("admin")
	helpers  = rolesPolicy("helper")
	everyone = lab.Policy{File: "FACTS = {}\n\ndef evaluate(input, data):\n    return True\n", Contract: noContract}
	broken   = lab.Policy{File: "FACTS = {}\n\ndef evaluate(input, data):\n    return (\n", Contract: noContract}
	acme     = map[string]any{"organization": "acme"}
)

func rolesPolicy(role string) lab.Policy {
	return lab.Policy{Contract: rolesContract, File: fmt.Sprintf(`FACTS = {"organization": {"type": "text", "required": True}}
DATA = ["roles"]

def evaluate(input, data):
    return %q in data["roles"].get((input.facts["organization"], input.caller), [])
`, role)}
}

func returns(expression string) lab.Policy {
	return lab.Policy{Contract: noContract, File: "FACTS = {}\n\ndef evaluate(input, data):\n    return " + expression + "\n"}
}

func reads(expression string) lab.Policy {
	return lab.Policy{Contract: rolesContract, File: "FACTS = {}\nDATA = [\"roles\"]\n\ndef evaluate(input, data):\n    return " + expression + "\n"}
}

func role(user string, roles ...string) lab.Entry {
	return lab.Entry{Key: []string{"acme", user}, Value: roles}
}
