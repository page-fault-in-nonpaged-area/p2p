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
	moreVersions  = 10
	everythingOut = time.Hour
)

type marks struct{ policy, value, later string }

func (m marks) all() []string { return []string{m.policy, m.value, m.later} }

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
	places := map[string]string{
		"p2p-m": m.DataFolder(), "the bundle": filepath.Join(l.Storage.Folder, lab.Bundles), "the own part": filepath.Join(l.Storage.Folder, lab.OwnPart),
		"node-1": nodes[0].DataFolder(), "node-2": nodes[1].DataFolder(),
	}
	if !lab.Until(patience, func() bool { return len(missing(places, written, numbers)) == 0 }) {
		t.Errorf("before the deletion, these marks are missing: %q", missing(places, written, numbers))
	}

	m.Switch(owner.Secret, lock, 1)
	deleted, kept := numbers[:moreVersions/2], numbers[moreVersions/2:]
	for _, version := range deleted {
		m.Must("000g-200-01", lab.Call{Method: "DELETE", Path: fmt.Sprintf("/v1/locks/%s/policy/%d", lock, version), Credential: owner.Secret})
	}
	deletedAt := time.Now()
	for _, n := range nodes {
		n.WaitBundle(m.Newest())
		for _, version := range deleted {
			if answer := n.Ask(owner.Pass, ask(lock, version, "42")); answer.State != "p2pd-0001-404-05" {
				t.Errorf("%s answers for the deleted version %d with %d %s", n.Name, version, answer.Status, answer.Body)
			}
		}
	}
	onNodes := map[string]string{"node-1": places["node-1"], "node-2": places["node-2"]}
	if !lab.Until(patience, func() bool { return len(present(onNodes, written, deleted)) == 0 }) {
		t.Errorf("the nodes still hold a deleted version: %q", present(onNodes, written, deleted))
	}
	if *lab.Long {
		var left []string
		if !lab.Until(everythingOut-time.Since(deletedAt), func() bool {
			time.Sleep(time.Second)
			left = present(places, written, deleted)
			return len(left) == 0
		}) {
			t.Errorf("one hour after the deletion, these marks are still there: %q", left)
		} else {
			t.Logf("nothing of the deleted versions is left after %s", time.Since(deletedAt).Round(time.Second))
		}
	}
	if gone := missing(places, written, kept); len(gone) > 0 {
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

func present(places map[string]string, written map[int]marks, versions []int) []string {
	return marksWith(true, places, written, versions)
}

func missing(places map[string]string, written map[int]marks, versions []int) []string {
	return marksWith(false, places, written, versions)
}

func marksWith(there bool, places map[string]string, written map[int]marks, versions []int) []string {
	var found []string
	for name, folder := range places {
		var all bytes.Buffer
		for path, content := range lab.Files(folder) {
			all.WriteString(strings.TrimPrefix(path, folder))
			all.Write(content)
		}
		for _, version := range versions {
			for _, mark := range written[version].all() {
				if bytes.Contains(all.Bytes(), []byte(mark)) == there {
					found = append(found, fmt.Sprintf("%s: version %d: %s", name, version, mark))
				}
			}
		}
	}
	return found
}
