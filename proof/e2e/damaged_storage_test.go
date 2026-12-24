package e2e

import (
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const isOldEnough = 11 * time.Minute

func TestOneHalfFileDuringACleaningHarmsNoNode(t *testing.T) {
	t.Parallel()
	l, _ := newLab(t)
	m := l.StartManager(nil)
	owner := m.NewApp("owner")
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.Secret, lock, "Admins.", admins, false)
	m.Fill(owner.Secret, lock, 1, "roles", role("42", "admin"))
	saved := l.StartNode("saved", nil)
	saved.WaitBundle(m.Release())
	saved.WaitSaved()

	before := len(lab.Files(filepath.Join(l.Storage.Folder, lab.Bundles)))
	l.Storage.MakeOlder(isOldEnough)
	var damaged atomic.Int64
	m.Storage.Set(func(r lab.Request) lab.Act {
		if r.Method != http.MethodGet || !strings.Contains(r.Object, "/parts/") {
			return lab.Act{}
		}
		return lab.Act{Change: func(reply *lab.Reply) {
			damaged.Add(1)
			reply.Body = reply.Body[:len(reply.Body)/2]
		}}
	})
	m.State.ByHand("UPDATE bundle_release SET cleaned_at = cleaned_at - interval '11 minutes'")
	answer := m.CallLocal(lab.CleanStorage)
	m.Storage.Open()
	left := len(lab.Files(filepath.Join(l.Storage.Folder, lab.Bundles)))
	t.Logf("the cleaning with %d half files answers %s, and leaves %d of %d files", damaged.Load(), answer.State, left, before)
	if damaged.Load() == 0 || left != before {
		t.Errorf("the cleaning deleted %d files that the bundle names", before-left)
	}
	if got := saved.Ask(owner.Pass, ask(lock, 1, "42")); got.Output() != "true" {
		t.Errorf("the node with a saved bundle answers %d %s", got.Status, got.Body)
	}
	fresh := l.NewNode("fresh", nil)
	fresh.Start()
	began := time.Now()
	right := lab.Until(20*time.Second, func() bool { return fresh.Ask(owner.Pass, ask(lock, 1, "42")).Output() == "true" })
	health, _ := fresh.Health()
	t.Logf("a new node is right: %t after %s, %s %q", right, time.Since(began).Round(time.Millisecond), health.Status, health.Problems)
	health, _ = m.Health()
	t.Logf("p2p-m says %s %q", health.Status, health.Problems)
	if !right {
		t.Error("a new node gets no complete bundle")
	}
}
