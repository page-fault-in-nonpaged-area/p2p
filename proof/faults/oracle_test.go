package faults

import (
	"testing"
	"time"
)

func TestOracleFindsWrongAnswers(t *testing.T) {
	h := newHistory()
	h.add(generation{number: 1, policy: 1, roles: 1})
	h.add(generation{number: 2, policy: 1, roles: 2})
	h.add(generation{number: 4, policy: 4, roles: 2, secondBroken: true})
	person := question{lock: mainLock, person: 3, known: true, caller: user(3)}
	stranger := question{lock: mainLock, person: 3, caller: user(3)}
	second := question{lock: secondLock, person: 3, known: true, caller: user(3)}
	own := person.own(2)
	for name, test := range map[string]struct {
		question question
		output   string
		bundle   int64
		class    class
	}{
		"right":                              {person, `[4,4,2,` + own + `]`, 4, answered},
		"right for nobody":                   {stranger, `[4,4,2,null]`, 4, answered},
		"right for OPA":                      {person, `[1,4,2,` + own + `]`, 0, answered},
		"policy of an older bundle":          {person, `[1,4,2,` + own + `]`, 4, wrong},
		"mark of an older bundle":            {person, `[4,2,2,` + own + `]`, 4, wrong},
		"last entry of an older bundle":      {person, `[4,4,1,` + own + `]`, 4, wrong},
		"own entry of an older bundle":       {person, `[4,4,2,` + person.own(1) + `]`, 4, wrong},
		"own entry of an older one for OPA":  {person, `[4,4,2,` + person.own(1) + `]`, 0, wrong},
		"a bundle that nobody held":          {person, `[4,3,2,` + own + `]`, 3, wrong},
		"a bundle that nobody held, for OPA": {person, `[3,4,2,` + own + `]`, 0, wrong},
		"no entry for a person":              {person, `[4,4,2,null]`, 4, wrong},
		"an entry for nobody":                {stranger, `[4,4,2,` + own + `]`, 4, wrong},
		"too short":                          {person, `[4,4,2]`, 4, wrong},
		"true":                               {person, `true`, 4, wrong},
		"slow":                               {question{lock: slowLock}, `[4,2,4]`, 4, answered},
		"another lock":                       {second, `[1,2,2,` + own + `]`, 2, answered},
		"a policy that did not load":         {second, `[4,4,2,` + own + `]`, 4, wrong},
		"slow over two bundles":              {question{lock: slowLock}, `[2,2,4]`, 4, wrong},
	} {
		if _, got := h.judge(test.question, []byte(test.output), test.bundle); got != test.class {
			t.Errorf("%s: the answer is %s, wanted %s", name, got, test.class)
		}
	}
}

func TestTallyFindsAnswersThatGoBack(t *testing.T) {
	all := newTally()
	older, newer := versions{1, 1, 1, 1}, versions{2, 1, 2, 1}
	before := all.now()
	all.add(reply{class: answered, versions: newer}, before, time.Millisecond)
	all.add(reply{class: answered, versions: older}, before, time.Millisecond)
	if counts := all.all(); counts[answered] != 2 {
		t.Errorf("two questions at the same time give %v", counts)
	}
	all.add(reply{class: answered, versions: older}, all.now(), time.Millisecond)
	if counts := all.all(); counts[wrong] != 1 {
		t.Errorf("an answer that goes back gives %v", counts)
	}
	if p99 := all.within(0.99); p99 < time.Millisecond || p99 > 1100*time.Microsecond {
		t.Errorf("99%% within %s", p99)
	}
}
