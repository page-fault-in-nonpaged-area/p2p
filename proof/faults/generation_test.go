package faults

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

type generation struct {
	number, policy, roles int64
	secondBroken          bool
}

type versions struct {
	bundle, policy, mark, roles int64
}

func (g generation) shown() versions {
	return versions{policy: g.policy, mark: g.number, roles: g.roles}
}

func (v versions) ofPolicyAndData() versions {
	v.bundle = 0
	return v
}

func (v versions) before(floor versions) bool {
	return v.bundle < floor.bundle || v.policy < floor.policy || v.mark < floor.mark || v.roles < floor.roles
}

func (v versions) highest(other versions) versions {
	return versions{max(v.bundle, other.bundle), max(v.policy, other.policy), max(v.mark, other.mark), max(v.roles, other.roles)}
}

type history struct {
	mutex  sync.RWMutex
	held   map[int64]generation
	newest generation
}

func newHistory() *history { return &history{held: map[int64]generation{}} }

func (h *history) add(g generation) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.held[g.number], h.newest = g, g
}

func (h *history) of(number int64) (generation, bool) {
	h.mutex.RLock()
	defer h.mutex.RUnlock()
	g, known := h.held[number]
	return g, known
}

func (h *history) knows(v versions) bool {
	h.mutex.RLock()
	defer h.mutex.RUnlock()
	policy, mark, roles := h.held[v.policy], h.held[v.mark], h.held[v.roles]
	return mark.number > 0 && policy.policy == v.policy && policy.number > 0 && roles.roles == v.roles && roles.number > 0
}

const (
	projects   = 100
	mainLock   = "lock_main"
	secondLock = "lock_second"
	slowLock   = "lock_slow"
	meanLock   = "lock_mean"
	last       = "last"
)

var roleNames = []string{"owner", "editor", "viewer", "guest", "auditor"}

func project(person int) string { return fmt.Sprintf("project-%03d", person%projects) }

func user(person int) string { return fmt.Sprintf("user-%07d", person) }

func roleOf(person int, roles int64) string {
	return roleNames[(int64(person)*31+roles)%int64(len(roleNames))]
}

type question struct {
	lock   string
	person int
	known  bool
	caller string
	turns  int64
}

func (q question) own(roles int64) string {
	if !q.known {
		return "null"
	}
	return fmt.Sprintf(`[%q,%d]`, roleOf(q.person, roles), roles)
}

func personQuestion(number int64, people int) question {
	const strangers = 10
	person := int(number * 7919 % int64(people+people/strangers))
	return question{lock: mainLock, person: person, known: person < people, caller: user(person)}
}

type class string

const (
	answered class = "answered"
	limited  class = "limited"
	refused  class = "refused"
	busy     class = "busy"
	unready  class = "unready"
	empty    class = "empty"
	late     class = "late"
	unsent   class = "unsent"
	broken   class = "broken"
	wrong    class = "wrong"
	strange  class = "strange"
)

var unanswered = []class{limited, refused, busy, unready, empty, late, unsent, broken}

func (h *history) judge(q question, output []byte, bundle int64) (versions, class) {
	var parts []json.RawMessage
	if json.Unmarshal(output, &parts) != nil {
		return versions{}, wrong
	}
	v := versions{bundle: bundle}
	numbers := map[string][]*int64{
		mainLock: {&v.policy, &v.mark, &v.roles}, secondLock: {&v.policy, &v.mark, &v.roles}, slowLock: {&v.mark, &v.roles},
	}[q.lock]
	if len(parts) != len(numbers)+1 {
		return v, wrong
	}
	for i, number := range numbers {
		if json.Unmarshal(parts[i], number) != nil {
			return v, wrong
		}
	}
	if q.lock == slowLock {
		g, _ := h.of(v.mark)
		v.policy = g.policy
	}
	wanted := q.own(v.roles)
	if q.lock == slowLock {
		wanted = fmt.Sprint(v.mark)
	}
	if string(parts[len(numbers)]) != wanted || !h.knows(v) {
		return v, wrong
	}
	if bundle > 0 {
		if g, held := h.of(bundle); !held || g.shown() != v.ofPolicyAndData() || g.secondBroken && q.lock == secondLock {
			return v, wrong
		}
	}
	return v, answered
}

func countOf(counts map[class]int64, classes ...class) int64 {
	sum := int64(0)
	for name, count := range counts {
		if slices.Contains(classes, name) {
			sum += count
		}
	}
	return sum
}
