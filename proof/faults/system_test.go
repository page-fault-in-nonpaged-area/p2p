package faults

import (
	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

type system interface {
	program() *lab.Program
	gate() *lab.Gate
	prepare(g generation) (publish func())
	publishWithoutSecondPolicy(g generation)
	harms(unused generation) []harm
	putBack(g generation)
	damageSaved() (damaged string)
	savedAll() bool
	wire(q question) []byte
	judge(q question, status int, body []byte) reply
	hostile() []attack
	isLook(r lab.Request) bool
}

type harm struct {
	name    string
	object  string
	problem string
	do      func()
}

type attack struct {
	name   string
	status int
	wire   []byte
}
