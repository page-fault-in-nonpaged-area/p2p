package e2e

import (
	"bytes"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	waitsWithoutRoot = 60 * time.Second
	newSeriesLimit   = 30 * time.Second
	skippedVersions  = 100
)

func TestAnOlderCopyOfTheDatabase(t *testing.T) {
	t.Parallel()
	l, _ := newLab(t)
	m := l.StartManager(nil)
	n := l.StartNode("node", nil)
	owner, asks := m.NewApp("owner"), m.NewApp("asks")
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.Secret, lock, "Everyone.", everyone, false)
	m.Allow(owner.Secret, lock, asks, "use")
	n.WaitBundle(m.Release())
	decides := func(when, bundle, state string) {
		t.Helper()
		health, err := n.Health()
		if answer := n.Ask(asks.Pass, ask(lock, 1, "42")); err != nil || health.Bundle != bundle || answer.State != "p2pd-0001-"+state {
			t.Errorf("%s, the node has the bundle %s and answers %d %s, wanted %s and %s (%v)", when, health.Bundle, answer.Status, answer.Body, bundle, state, err)
		}
	}
	first := m.Newest()
	decides("before the copy", first, "200-01")

	m.Stop()
	older := l.NewManagerOn(m.State.Copy(), "older", nil)
	m.Start()
	m.Must("000d-200-01", lab.Call{Method: http.MethodDelete, Path: "/v1/locks/" + lock + "/associations/" + asks.ID, Credential: owner.Secret})
	newest := m.Release()
	n.WaitBundle(newest)
	decides("after the change", newest, "403-03")

	older.Start()
	stopped := func(when string) {
		t.Helper()
		older.WaitHealth("not_ready", lab.OtherBundle)
		for state, call := range map[string]lab.Call{
			"0009-503-04": {Method: http.MethodGet, Path: "/v1/locks", Credential: owner.Secret},
			"0001-503-04": {Method: http.MethodPost, Path: "/v1/apps", Body: object{"name": "refused"}},
			"000y-503-02": {Method: http.MethodPost, Path: lab.ReleaseBundle},
		} {
			if answer := older.Call(call); answer.State != "p2pm-"+state {
				t.Errorf("%s, the older copy answers %s with %d %s, wanted %s", when, call.Path, answer.Status, answer.Body, state)
			}
		}
	}
	root := l.Storage.Root(lab.Bundles)
	stopped("beside a newer bundle")
	if !bytes.Equal(l.Storage.Root(lab.Bundles), root) {
		t.Error("the older copy changed the root in the storage")
	}
	decides("beside the older copy", newest, "403-03")

	l.Storage.DeleteRoot()
	if !lab.Until(newSeriesLimit, l.Storage.HasRoot) {
		t.Fatal("the right p2p-m does not send a root again")
	}
	n.WaitBundle(m.Newest())
	newest = m.Newest()
	decides("after the right p2p-m brought the root back", newest, "403-03")
	stopped("after the right p2p-m brought the root back")
	if !lab.Until(patience, func() bool {
		return slices.Equal(older.State.Rows("SELECT problem FROM bundle_release"), []string{"other_bundle"})
	}) {
		t.Fatal("the older copy does not see the root that came back")
	}
	m.Stop()

	l.Storage.DeleteRoot()
	deletedAt := time.Now()
	for !l.Storage.HasRoot() && time.Since(deletedAt) < waitsWithoutRoot+newSeriesLimit {
		if time.Since(deletedAt) < waitsWithoutRoot/2 {
			decides("without a root", newest, "403-03")
		}
		time.Sleep(time.Second)
	}
	if waited := time.Since(deletedAt); !l.Storage.HasRoot() || waited < waitsWithoutRoot {
		t.Fatalf("%s after the deletion of the root, the storage has a root: %t. A new series needs %s", waited, l.Storage.HasRoot(), waitsWithoutRoot)
	}
	older.WaitHealth("healthy")
	n.WaitBundle(older.Newest())
	n.WaitHealth("healthy")
	last := older.Newest()
	if seriesOf(t, last) <= seriesOf(t, newest) {
		t.Errorf("the new bundle %s has no higher series than %s", last, newest)
	}
	decides("with the state of the older copy", last, "200-01")
	if version := older.Publish(owner.Secret, lock, "One more.", everyone, false); version != 2+skippedVersions {
		t.Errorf("the next version is %d, wanted %d", version, 2+skippedVersions)
	}
	if !lab.Until(patience, func() bool {
		return slices.ContainsFunc(l.Receiver.Records("older"), func(record map[string]any) bool {
			return record["kind"] == "series_started" && record["credential"] == "none"
		})
	}) {
		t.Error("the log of changes has no record of the new series")
	}
}

func seriesOf(t *testing.T, number string) int64 {
	t.Helper()
	text, _, _ := strings.Cut(number, "-")
	series, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return series
}
