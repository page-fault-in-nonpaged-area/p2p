package e2e

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"testing"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const oneEntry = `policy_data_id = (SELECT id FROM policy_data WHERE lock_id = $1 AND version = 1 AND name = 'roles') AND key = ARRAY['acme', $2]`

var idOfHand = regexp.MustCompile(`^chg_[0-9a-f]{26}$`)

type byHand struct {
	t       *testing.T
	lab     *lab.Lab
	manager *lab.Manager
	node    *lab.Node
	seen    int
}

type handChange struct {
	name             string
	pass             string
	question         lab.Question
	before, after    string
	table, operation string
	statement        string
	values           []any
}

func (h *byHand) records() []map[string]any {
	return slices.DeleteFunc(h.lab.Receiver.Records(h.manager.Name), func(record map[string]any) bool {
		return record["kind"] != "changed_by_hand"
	})
}

func (h *byHand) decides(pass string, question lab.Question) string {
	answer := h.node.Ask(pass, question)
	return answer.State[len("p2pd-0001-"):] + " " + answer.Output()
}

func (h *byHand) do(c handChange) {
	h.t.Helper()
	h.node.WaitBundle(h.manager.Newest())
	if got := h.decides(c.pass, c.question); got != c.before {
		h.t.Fatalf("%s: before it, the node gives %q, wanted %q", c.name, got, c.before)
	}
	number := h.manager.Newest()
	if rows := h.manager.State.ByHand(c.statement, c.values...); rows != 1 {
		h.t.Fatalf("%s: the statement changed %d rows", c.name, rows)
	}
	var got string
	if !lab.Until(3*patience, func() bool { got = h.decides(c.pass, c.question); return got == c.after }) {
		h.t.Fatalf("%s: after %s, the node gives %q, wanted %q", c.name, 3*patience, got, c.after)
	}
	if after := h.manager.Newest(); after == number {
		h.t.Errorf("%s: the change took no number", c.name)
	}
	h.checkRecords(c)
}

func (h *byHand) checkRecords(c handChange) {
	h.t.Helper()
	isIt := func(record map[string]any) bool {
		return record["table"] == c.table && record["operation"] == c.operation
	}
	var records []map[string]any
	if !lab.Until(patience, func() bool { records = h.records()[h.seen:]; return slices.ContainsFunc(records, isIt) }) {
		h.t.Fatalf("%s: no record says %s of %s: %v", c.name, c.operation, c.table, records)
	}
	h.seen += len(records)
	for _, record := range records {
		wanted := object{
			"kind": "changed_by_hand", "id": required, "time": required, "credential": "database",
			"database_user": h.manager.State.User(), "bundle": h.manager.Newest(), "table": required, "operation": required,
		}
		if problems := unlike(record, wanted); len(problems) > 0 || !idOfHand.MatchString(fmt.Sprint(record["id"])) {
			h.t.Errorf("%s: the record %v is wrong: %q", c.name, record, problems)
		}
	}
}

func TestChangesByHandReachTheNode(t *testing.T) {
	t.Parallel()
	l, _ := newLab(t)
	h := &byHand{t: t, lab: l, manager: l.StartManager(nil), node: l.StartNode("node", nil)}
	m := h.manager
	owner, leaves, stranger := m.NewApp("owner"), m.NewApp("leaves"), m.NewApp("stranger")
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.Secret, lock, "Admins.", admins, false)
	m.Fill(owner.Secret, lock, 1, "roles", role("1", "admin"), role("2", "helper"), role("3", "helper"))
	m.Publish(owner.Secret, lock, "Helpers.", helpers, true)
	m.Switch(owner.Secret, lock, 1)
	m.Allow(owner.Secret, lock, leaves, "use")
	data := "/v1/locks/" + lock + "/policy/1/data/roles"
	add := func(credential, revision, user string) lab.Call {
		return lab.Call{Method: http.MethodPatch, Path: data, Credential: credential, Body: lab.Change{Revision: revision, Put: []lab.Entry{role(user, "admin")}}}
	}

	h.do(handChange{
		"an app deleted by hand", leaves.Pass, ask(lock, 1, "1"), "200-01 true", "401-02 ", "apps", "delete",
		"DELETE FROM apps WHERE id = $1", []any{leaves.ID},
	})
	if answer := m.Call(lab.Call{Method: http.MethodGet, Path: "/v1/locks", Credential: leaves.Secret}); answer.Status != http.StatusUnauthorized {
		t.Errorf("p2p-m answers the deleted app with %d %s", answer.Status, answer.Body)
	}

	before := m.Revision(owner.Secret, lock, 1, "roles")
	h.do(handChange{
		"an entry changed by hand", owner.Pass, ask(lock, 1, "2"), "200-01 false", "200-01 true", "policy_data_entries", "update",
		`UPDATE policy_data_entries SET value = '["admin"]' WHERE ` + oneEntry, []any{lock, "2"},
	})
	m.Must("000i-409-06", add(owner.Secret, before, "2"))
	h.do(handChange{
		"an entry deleted by hand", owner.Pass, ask(lock, 1, "1"), "200-01 true", "200-01 false", "policy_data_entries", "delete",
		"DELETE FROM policy_data_entries WHERE " + oneEntry, []any{lock, "1"},
	})

	h.do(handChange{
		"access given by hand", stranger.Pass, ask(lock, 1, "2"), "403-03 ", "200-01 true", "associations", "insert",
		"INSERT INTO associations (lock_id, app_id, access) VALUES ($1, $2, 'use')", []any{lock, stranger.ID},
	})
	revision := m.Revision(owner.Secret, lock, 1, "roles")
	if answer := m.Call(add(stranger.Secret, revision, "3")); answer.Status != http.StatusForbidden {
		t.Errorf("an app with the access use changes data, and gets %d %s", answer.Status, answer.Body)
	}
	if rows := m.State.ByHand("UPDATE associations SET access = 'read_write' WHERE lock_id = $1 AND app_id = $2", lock, stranger.ID); rows != 1 {
		t.Fatalf("the access of %d apps was raised", rows)
	}
	h.checkRecords(handChange{name: "access raised by hand", table: "associations", operation: "update"})
	m.Must("000i-200-01", add(stranger.Secret, m.Revision(stranger.Secret, lock, 1, "roles"), "3"))
	h.node.WaitBundle(m.Newest())
	if got := h.decides(stranger.Pass, ask(lock, 1, "3")); got != "200-01 true" {
		t.Errorf("after a change with the raised access, the node gives %q", got)
	}

	m.Must("000i-200-01", add(owner.Secret, m.Revision(owner.Secret, lock, 1, "roles"), "4"))
	h.do(handChange{
		"the current version changed by hand", owner.Pass, ask(lock, "current", "4"), "200-01 true", "200-01 false", "locks", "update",
		"UPDATE locks SET current_version = 2 WHERE id = $1", []any{lock},
	})
	m.WaitHealth("healthy")
	h.node.WaitHealth("healthy")
}
