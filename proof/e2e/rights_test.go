package e2e

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

type part struct {
	credential, app, lock, shared string
}

type rights struct {
	t       *testing.T
	manager *lab.Manager
	lock    string
}

func TestWhoCanDoWhat(t *testing.T) {
	t.Parallel()
	l, _ := newLab(t)
	m := l.StartManager(nil)
	owner := m.NewApp("owner")
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.Secret, lock, "First.", admins, false)
	m.Fill(owner.Secret, lock, 1, "roles", role("42", "admin"))
	m.Switch(owner.Secret, lock, 1)
	apps := map[string]lab.App{"owner": owner}
	for _, level := range []string{"none", "waits", "use", "read", "read_write"} {
		app := m.NewApp(level)
		apps[level] = app
		switch level {
		case "none":
		case "waits":
			m.Must("000c-200-02", access(lock, app, app.Secret, "use"))
		default:
			m.Must("000c-200-01", access(lock, app, m.Master, level))
		}
	}
	shared := m.Must("000j-201-01", lab.Call{Method: "POST", Path: "/v1/shared_policies", Credential: owner.Secret,
		Body: form("x", admins, "name", "Admins")}).Text("shared_policy")

	r := rights{t, m, lock}
	at := func(credential string) part {
		return part{credential: credential, app: owner.ID, lock: lock, shared: shared}
	}
	other := func(place part, change func(*part)) part { change(&place); return place }
	noLock := func(credential string) part { return other(at(credential), func(p *part) { p.lock = "lock_unknown" }) }
	noApp := func(credential string) part { return other(at(credential), func(p *part) { p.app = "app_unknown" }) }
	noShared := func(credential string) part {
		return other(at(credential), func(p *part) { p.shared = "policy_unknown" })
	}

	r.check("| Operation | No credential | App | Data pass |", nil,
		[]part{at("")}, []part{at(owner.Secret)}, []part{at(owner.DataPass)}, []part{at(owner.PublishPass)}, []part{at(m.Master)})
	r.check("| Operation | App, own ID | App, other or unknown ID |", nil,
		[]part{at(owner.Secret)}, []part{at(apps["read"].Secret), noApp(owner.Secret)}, []part{at(owner.DataPass), at(owner.PublishPass)},
		[]part{at(m.Master)}, []part{noApp(m.Master)})
	r.check("| Operation | App | Data pass, publish pass | Master key |", nil,
		[]part{at(apps["none"].Secret)}, []part{at(owner.DataPass), at(owner.PublishPass)}, []part{at(m.Master)},
		[]part{noShared(owner.Secret), noShared(m.Master)})

	levels := []string{"none", "waits", "use", "read", "read_write", "owner"}
	var secrets, dataPasses, publishPasses [][]part
	for _, level := range levels {
		app := apps[level]
		secrets = append(secrets, []part{at(app.Secret)})
		dataPasses = append(dataPasses, []part{at(app.DataPass)})
		publishPasses = append(publishPasses, []part{at(app.PublishPass)})
	}
	secrets[0] = append(secrets[0], noLock(owner.Secret))
	const ofApps = "| Operation | Unknown lock, or no access | Waits |"
	r.check(ofApps, nil, secrets...)
	const ofOthers = "| Operation | Data pass | Publish pass | Master key, lock is there |"
	for _, row := range tableOf(t, "credentials.md", ofOthers) {
		operation := words(row[0])[0]
		r.asAppOr(operation, row[1], ofApps, dataPasses)
		r.asAppOr(operation, row[2], ofApps, publishPasses)
		if row[3] == "as owner" {
			r.check(ofApps, []string{operation}, nil, nil, nil, nil, nil, []part{at(m.Master)})
		} else {
			r.want(operation, row[3], at(m.Master))
		}
		r.want(operation, row[4], noLock(m.Master))
	}

	for level, app := range apps {
		answer := m.Must("0009-200-05", lab.Call{Method: "GET", Path: "/v1/locks", Credential: app.Secret})
		if sees := strings.Contains(string(answer.Body), lock); sees != (level != "none") {
			t.Errorf("list_locks shows an app with the access %s: %s", level, answer.Body)
		}
	}
}

func access(lock string, app lab.App, credential, level string) lab.Call {
	return lab.Call{Method: "PUT", Path: "/v1/locks/" + lock + "/associations/" + app.ID, Credential: credential, Body: object{"access": level}}
}

func (r rights) check(header string, only []string, columns ...[]part) {
	r.t.Helper()
	for _, row := range tableOf(r.t, "credentials.md", header) {
		operation := words(row[0])[0]
		if operation == "check_health" || only != nil && !slices.Contains(only, operation) {
			continue
		}
		cell := ""
		for i, places := range columns {
			switch given := row[i+1]; {
			case given == "as app":
				cell = row[2]
			case len(statesIn(given)) > 0:
				cell = given
			}
			for _, place := range places {
				r.want(operation, cell, place)
			}
		}
	}
}

func (r rights) asAppOr(operation, cell, table string, passes [][]part) {
	r.t.Helper()
	if cell == "as app" {
		r.check(table, []string{operation}, passes...)
		return
	}
	for _, places := range passes {
		r.want(operation, cell, places[0])
	}
}

func (r rights) want(operation, cell string, place part) {
	r.t.Helper()
	states := statesIn(cell)
	if strings.HasPrefix(operation, "delete_") && !slices.ContainsFunc(states, func(state string) bool { return state[5] == '4' }) {
		return
	}
	call := requests(lab.App{ID: place.app}, place.lock, place.shared)[operation]
	call.Credential = place.credential
	if operation == "change_data" {
		revision := r.manager.Revision(r.manager.Master, r.lock, 1, "roles")
		call.Body = lab.Change{Revision: revision, Remove: [][]string{{"acme", "nobody"}}}
	}
	answer := r.manager.Call(call)
	if _, state, _ := strings.Cut(answer.State, "-"); !slices.Contains(states, state) {
		r.t.Errorf("%s with %.7s at %s gives %d %s, and credentials.md says %s", operation, place.credential, call.Path, answer.Status, answer.Body, cell)
	}
	if _, view, shows := strings.Cut(cell, "view "); shows && operation == "show_lock" {
		r.checkView(view[:1], answer)
	}
}

func (r rights) checkView(view string, answer lab.Answer) {
	r.t.Helper()
	shown := fieldsOf(answer.Body)
	for _, always := range []string{"lock", "name", "description", "metadata", "status", "message", "state"} {
		delete(shown, always)
	}
	wanted := map[string][]string{
		"1": {"access", "asks_for"}, "2": {"access", "current_version", "versions"},
		"3": {"access", "current_version", "versions"}, "4": {"current_version", "versions"},
	}[view]
	if got := slices.Sorted(maps.Keys(shown)); !slices.Equal(got, wanted) {
		r.t.Errorf("view %s has the fields %v, wanted %v", view, got, wanted)
	}
	versions, _ := shown["versions"].([]any)
	for _, version := range versions {
		if _, there := version.(object)["missing_data"]; there != (view >= "3") {
			r.t.Errorf("view %s shows this version: %v", view, version)
		}
	}
}
