package e2e

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard"
	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard/guardtest"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	patience = 10 * time.Second
	anyTries = -1
)

type app struct {
	t     *testing.T
	pass  string
	roots *x509.CertPool
}

type check struct {
	address string
	lock    string
	version guard.Version
	facts   guard.Facts
	limit   time.Duration
}

func (a app) guard(c check) *guard.Guard {
	a.t.Helper()
	g, err := guard.New(c.lock, c.version, guard.Options{
		Address: c.address, Roots: a.roots, TimeLimit: c.limit,
		Pass: func(context.Context) (string, error) { return a.pass, nil },
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return g
}

func (a app) run(ctx context.Context, c check) error {
	a.t.Helper()
	ran := 0
	err := a.guard(c).Run(ctx, "42", c.facts, func() { ran++ })
	if err == nil && ran != 1 || err != nil && ran != 0 {
		a.t.Errorf("Run gives %v, and the block ran %d times", err, ran)
	}
	return err
}

func (a app) closed(ctx context.Context, c check, reason guard.Reason, state string, tries int) {
	a.t.Helper()
	var none *guard.NoDecisionError
	if err := a.run(ctx, c); !errors.As(err, &none) || none.Reason != reason || none.State != state || tries != anyTries && none.Tries != tries {
		a.t.Errorf("Run gives %v (%+v), wanted %s with the state %q after %d tries", err, none, reason, state, tries)
	}
}

func (a app) open(c check) {
	a.t.Helper()
	if err := a.run(a.t.Context(), c); err != nil {
		a.t.Errorf("the block stays closed: %v", err)
	}
}

func TestEveryReasonOfTheGuard(t *testing.T) {
	t.Parallel()
	l, _ := newLab(t)
	one, two := l.NewAppAlone("app_one"), l.NewAppAlone("app_two")
	policies := versions(rolesPolicy("admin"), returns(`"yes"`), returns("False"), stops, neverEnd, broken, rolesPolicy("admin"),
		returns(`"true"`), returns("1"), returns("None"), returns("[True]"), returns(`{"a": True}`), returns("{1: True}"), returns("len"),
		returns(`input.facts["month"]`), returns(`input.facts.get("month") == None or True`), reads(`data["other"].get(("acme", "42"))`),
		reads(`data["roles"].get(("acme", 42)) == None`), reads(`data["roles"].get("acme") == None`))
	for _, i := range []int{0, len(policies) - 3, len(policies) - 2, len(policies) - 1} {
		policies[i].Data = map[string][]lab.Entry{"roles": {role("42", "admin")}}
	}
	l.PutBundle(lab.Document(
		lab.Lock{ID: "lock_bills", Apps: []lab.App{one}, Versions: policies},
		lab.Lock{ID: "lock_other", Apps: []lab.App{two}, Current: 1, Versions: versions(everyone)},
	), 1)
	n := l.NewNode("node", lab.Settings{"limits": lab.Settings{"decisions_at_once": 1, "wait_when_busy": "1ms", "decision_time": "1s", "decision_steps": 100000000}})
	n.Start()
	n.WaitHealth("degraded", "The node cannot load one (1) policy.")
	empty := l.NewStandalone("empty", nil)
	empty.Start()

	user := app{t, one.Pass, l.Authority.Roots}
	bills := func(version int64) check {
		return check{n.URL, "lock_bills", guard.VersionNumber(version), guard.Facts{"organization": "acme"}, patience}
	}
	good := bills(1)
	user.open(good)

	for _, c := range []struct {
		change func(*check)
		reason guard.Reason
		state  string
		tries  int
	}{
		{func(c *check) { c.facts = guard.Facts{"": 1} }, guard.ReasonBadRequest, "0001-400-00", 1},
		{func(c *check) { c.lock = "lock_other" }, guard.ReasonAppNotAssociated, "0001-403-03", 1},
		{func(c *check) { c.lock = "lock_unknown" }, guard.ReasonLockUnknown, "0001-404-04", 1},
		{func(c *check) { c.version = guard.VersionNumber(99) }, guard.ReasonVersionNotFound, "0001-404-05", 2},
		{func(c *check) { c.version = guard.CurrentVersion() }, guard.ReasonVersionNotFound, "0001-404-0d", 2},
		{func(c *check) { c.facts = nil }, guard.ReasonFactMissingOrWrong, "0001-422-06", 1},
		{func(c *check) { c.facts = guard.Facts{"organization": 1} }, guard.ReasonFactMissingOrWrong, "0001-422-06", 1},
		{func(c *check) { c.version = guard.VersionNumber(7) }, guard.ReasonDataSetUnavailable, "0001-422-07", 1},
		{func(c *check) { c.version = guard.VersionNumber(6) }, guard.ReasonPolicyNotLoaded, "0001-422-08", 1},
		{func(c *check) { c.version = guard.VersionNumber(4) }, guard.ReasonPolicyFailed, "0001-422-09", 1},
		{func(c *check) { c.version = guard.VersionNumber(5) }, guard.ReasonLimitReached, "0001-422-0a", 1},
		{func(c *check) { c.address = empty.URL }, guard.ReasonNodeNotReady, "0001-503-0c", 2},
		{func(c *check) { c.version = guard.VersionNumber(2) }, guard.ReasonOutputNotBoolean, "0001-200-01", 1},
	} {
		asked := good
		c.change(&asked)
		user.closed(t.Context(), asked, c.reason, "dev/p-p2pd-"+c.state, c.tries)
	}

	for version := int64(8); version <= 12; version++ {
		user.closed(t.Context(), bills(version), guard.ReasonOutputNotBoolean, "dev/p-p2pd-0001-200-01", 1)
	}
	for version := int64(13); version <= int64(len(policies)); version++ {
		asked := bills(version)
		asked.facts = guard.Facts{"organization": "acme", "month": 5}
		user.closed(t.Context(), asked, guard.ReasonPolicyFailed, "dev/p-p2pd-0001-422-09", 1)
	}

	var denied *guard.DeniedError
	if err := user.run(t.Context(), bills(3)); !errors.Is(err, guard.ErrDenied) || !errors.As(err, &denied) || denied.Version != 3 {
		t.Errorf("the output false gives %v", err)
	}
	stranger := user
	stranger.pass = l.NewAppAlone("app_nobody").Pass
	stranger.closed(t.Context(), good, guard.ReasonAppNotProven, "dev/p-p2pd-0001-401-02", 1)

	busy := make(chan struct{})
	go func() {
		defer close(busy)
		user.closed(t.Context(), bills(5), guard.ReasonLimitReached, "dev/p-p2pd-0001-422-0a", 1)
	}()
	overloaded := lab.Until(time.Second, func() bool { return reasonOf(user.run(t.Context(), good)) == guard.ReasonNodeOverloaded })
	if <-busy; !overloaded {
		t.Error("no check gets node_overloaded")
	}
	user.open(good)
	n.CallLocal(lab.SendRecords)
	if records := l.Receiver.Records("node"); len(records) < 15 {
		t.Errorf("the receiver has %d records", len(records))
	}
	wrongAnswers(t, l, n, user, good)
	brokenConnections(t, l, n, user, good)
}

func wrongAnswers(t *testing.T, l *lab.Lab, n *lab.Node, user app, good check) {
	between := l.NewGate("between", n.URL)
	good.address = between.URL
	replace := func(old, new string) func(*lab.Reply) {
		return func(reply *lab.Reply) { reply.Body = []byte(strings.Replace(string(reply.Body), old, new, 1)) }
	}
	for name, c := range map[string]struct {
		change func(*lab.Reply)
		reason guard.Reason
		state  string
	}{
		"half of the body":  {func(reply *lab.Reply) { reply.Body = reply.Body[:len(reply.Body)/2] }, guard.ReasonAnswerInvalid, ""},
		"no body":           {func(reply *lab.Reply) { reply.Body = nil }, guard.ReasonAnswerInvalid, ""},
		"two outputs":       {replace(`{`, `{"output":true,`), guard.ReasonAnswerInvalid, ""},
		"no output":         {replace(`"output"`, `"Output"`), guard.ReasonAnswerInvalid, ""},
		"another operation": {replace("0001-200-01", "0002-200-01"), guard.ReasonAnswerInvalid, ""},
		"another status":    {func(reply *lab.Reply) { reply.Status = http.StatusForbidden }, guard.ReasonAnswerInvalid, ""},
		"another lock":      {replace(`"lock_bills"`, `"lock_other"`), guard.ReasonAnswerMismatch, "dev/p-p2pd-0001-200-01"},
		"another version":   {replace(`"version":1`, `"version":2`), guard.ReasonAnswerMismatch, "dev/p-p2pd-0001-200-01"},
		"the text true":     {replace(`:true`, `:"true"`), guard.ReasonOutputNotBoolean, "dev/p-p2pd-0001-200-01"},
		"a page of HTML":    {func(reply *lab.Reply) { reply.Header.Set("Content-Type", "text/html") }, guard.ReasonAnswerInvalid, ""},
	} {
		between.Open()
		user.open(good)
		between.Set(func(lab.Request) lab.Act { return lab.Act{Change: c.change} })
		t.Run(name, func(t *testing.T) {
			app{t, user.pass, user.roots}.closed(t.Context(), good, c.reason, c.state, 1)
		})
	}
	between.Cut()
	user.closed(t.Context(), good, guard.ReasonNodeUnreachable, "", 2)
	between.Set(func(lab.Request) lab.Act { return lab.Act{Wait: patience} })
	short := good
	short.limit = 500 * time.Millisecond
	user.closed(t.Context(), short, guard.ReasonTimedOut, "", anyTries)

	standIn, ran := guardtest.New(t), 0
	err := standIn.Guard("lock_bills", guard.VersionNumber(1)).Run(t.Context(), "42", good.facts, func() { ran++ })
	if reasonOf(err) != guard.ReasonLockUnknown || ran != 0 {
		t.Errorf("a stand-in that allows nothing gives %v, and the block ran %d times", err, ran)
	}
}

func reasonOf(err error) guard.Reason {
	var none *guard.NoDecisionError
	if !errors.As(err, &none) {
		return ""
	}
	return none.Reason
}

func brokenConnections(t *testing.T, l *lab.Lab, n *lab.Node, user app, good check) {
	stranger := user
	stranger.roots = l.NewAuthority("another").Roots
	stranger.closed(t.Context(), good, guard.ReasonNodeNotTrusted, "", 1)
	plain := good
	plain.address = "https" + n.Local[len("http"):]
	user.closed(t.Context(), plain, guard.ReasonNodeNotTrusted, "", 1)
	other := lab.New(t)
	visitor, wrongService := user, good
	visitor.roots, wrongService.address = other.Authority.Roots, other.StartManager(nil).URL
	visitor.closed(t.Context(), wrongService, guard.ReasonAnswerInvalid, "", 1)

	short := good
	short.limit = 500 * time.Millisecond
	n.Pause()
	user.closed(t.Context(), short, guard.ReasonTimedOut, "", anyTries)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	user.closed(ctx, good, guard.ReasonCanceled, "", anyTries)
	n.Continue()
	user.open(good)

	n.Stop()
	user.closed(t.Context(), good, guard.ReasonNodeUnreachable, "", 2)

	address, _, _ := net.SplitHostPort(strings.TrimPrefix(n.URL, "https://"))
	for name, pair := range map[string]lab.Pair{
		"ended":          l.Authority.Issue("ended", address, time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour)),
		"of-another":     l.Authority.Issue("of-another", "127.0.0.1", time.Now().Add(-time.Hour), time.Now().Add(time.Hour)),
		"of-another-one": l.NewAuthority("third").Issue("of-another-one", address, time.Now().Add(-time.Hour), time.Now().Add(time.Hour)),
	} {
		n.Configure(lab.Settings{"certificate_file": pair.Certificate, "certificate_key_file": pair.Key})
		n.Launch()
		if !lab.Until(patience, func() bool { return reasonOf(user.run(t.Context(), good)) == guard.ReasonNodeNotTrusted }) {
			t.Errorf("a node with the certificate %q is not refused", name)
		}
		n.Kill()
	}
}
