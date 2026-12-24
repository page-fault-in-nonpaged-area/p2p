package e2e

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	moreVersions   = 10
	everythingOut  = time.Hour
	olderThanFiles = 11 * time.Minute
)

type marks struct{ policy, value, later string }

func (m marks) all() []string { return []string{m.policy, m.value, m.later} }

type places map[string]func() []byte

func filesIn(folder string) func() []byte {
	return func() []byte {
		var all bytes.Buffer
		for path, content := range lab.Files(folder) {
			all.WriteString(strings.TrimPrefix(path, folder))
			all.Write(content)
		}
		return all.Bytes()
	}
}

func TestOtherVersionsChangeNothing(t *testing.T) {
	t.Parallel()
	l, w := newLab(t)
	m := l.StartManager(nil)
	nodes := []*lab.Node{l.StartNode("node-1", nil), l.StartNode("node-2", nil)}
	owner := m.NewApp("owner")
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.Secret, lock, "The first.", admins, false)
	m.Fill(owner.Secret, lock, 1, "roles", role("42", "admin"), role("43", "helper"))
	m.Switch(owner.Secret, lock, 1)
	stop := make(chan struct{})
	var asking sync.WaitGroup
	for _, n := range nodes {
		n.WaitBundle(m.Newest())
		asking.Go(func() { askAllTheTime(t, l, n, owner, lock, stop) })
	}

	written := map[int]marks{}
	for range moreVersions {
		mark := marks{"policy" + rand.Text(), "value" + rand.Text(), "later" + rand.Text()}
		policy := rolesPolicy("admin")
		policy.File += "\nMARK = \"" + mark.policy + "\"\n"
		version := m.Publish(owner.Secret, lock, "One more.", policy, false)
		m.Fill(owner.Secret, lock, version, "roles", role("42", mark.value), role("43", "admin"))
		m.Change(owner.Secret, lock, version, "roles", lab.Change{Put: []lab.Entry{role("44", mark.later)}, Remove: [][]string{{"acme", "43"}}})
		written[version] = mark
	}
	numbers := slices.Sorted(maps.Keys(written))
	m.Switch(owner.Secret, lock, numbers[0])
	for _, n := range nodes {
		n.WaitBundle(m.Newest())
	}
	database := places{"the database": m.State.Content}
	onNodes := places{"node-1": filesIn(nodes[0].DataFolder()), "node-2": filesIn(nodes[1].DataFolder())}
	everywhere := places{"the bundle": filesIn(filepath.Join(l.Storage.Folder, lab.Bundles))}
	maps.Copy(everywhere, database)
	maps.Copy(everywhere, onNodes)
	if !lab.Until(patience, func() bool { return len(missing(everywhere, written, numbers)) == 0 }) {
		t.Errorf("before the deletion, these marks are missing: %q", missing(everywhere, written, numbers))
	}

	m.Switch(owner.Secret, lock, 1)
	deleted, kept := numbers[:moreVersions/2], numbers[moreVersions/2:]
	for _, version := range deleted {
		m.Must("000g-200-01", lab.Call{Method: "DELETE", Path: fmt.Sprintf("/v1/locks/%s/policy/%d", lock, version), Credential: owner.Secret})
	}
	deletedAt := time.Now()
	if left := present(database, written, deleted); len(left) > 0 {
		t.Errorf("the database still holds a deleted version: %q", left)
	}
	for _, n := range nodes {
		n.WaitBundle(m.Newest())
		for _, version := range deleted {
			if answer := n.Ask(owner.Pass, ask(lock, version, "42")); answer.State != "p2pd-0001-404-05" {
				t.Errorf("%s answers for the deleted version %d with %d %s", n.Name, version, answer.Status, answer.Body)
			}
		}
	}
	if !lab.Until(patience, func() bool { return len(present(onNodes, written, deleted)) == 0 }) {
		t.Errorf("the nodes still hold a deleted version: %q", present(onNodes, written, deleted))
	}
	if !*lab.Long {
		l.Storage.MakeOlder(olderThanFiles)
		m.CleanNow()
		if left := present(everywhere, written, deleted); len(left) > 0 {
			t.Errorf("after a cleaning, these marks of deleted versions are still there: %q", left)
		}
	} else {
		var left []string
		if !lab.Until(everythingOut-time.Since(deletedAt), func() bool {
			time.Sleep(time.Second)
			left = present(everywhere, written, deleted)
			return len(left) == 0
		}) {
			t.Errorf("one hour after the deletion, these marks are still there: %q", left)
		} else {
			t.Logf("nothing of the deleted versions is left after %s", time.Since(deletedAt).Round(time.Second))
		}
	}
	if gone := missing(everywhere, written, kept); len(gone) > 0 {
		t.Errorf("marks of versions that nobody deleted are gone: %q", gone)
	}
	close(stop)
	asking.Wait()
	m.WaitHealth("healthy")
	for _, n := range nodes {
		n.WaitHealth("healthy")
	}
	w.checkNodeRecords(l, nodes...)
}

func askAllTheTime(t *testing.T, l *lab.Lab, n *lab.Node, app lab.App, lock string, stop chan struct{}) {
	const pause = 50 * time.Millisecond
	wanted := map[string]string{"42": "true", "43": "false", "44": "false"}
	count, wrong := 0, 0
	for {
		for user, output := range wanted {
			answer, err := l.Try(n.URL, lab.Call{Method: "POST", Path: "/v1/decisions", Credential: app.Pass, Body: ask(lock, 1, user)})
			if count++; err != nil || answer.Status != 200 || answer.Output() != output {
				if wrong++; wrong < 5 {
					t.Errorf("caller %s gets %v %d %s from version 1", user, err, answer.Status, answer.Body)
				}
			}
		}
		select {
		case <-stop:
			t.Logf("%s answered %d questions about version 1, and %d of them wrong", n.Name, count, wrong)
			return
		case <-time.After(pause):
		}
	}
}

func present(in places, written map[int]marks, versions []int) []string {
	return marksWith(true, in, written, versions)
}

func missing(in places, written map[int]marks, versions []int) []string {
	return marksWith(false, in, written, versions)
}

func marksWith(there bool, in places, written map[int]marks, versions []int) []string {
	var found []string
	for name, content := range in {
		all := content()
		for _, version := range versions {
			for _, mark := range written[version].all() {
				if bytes.Contains(all, []byte(mark)) == there {
					found = append(found, fmt.Sprintf("%s: version %d: %s", name, version, mark))
				}
			}
		}
	}
	return found
}
