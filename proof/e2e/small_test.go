package e2e

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	smallLimit    = 100
	kept          = 8
	betweenLooks  = 1300 * time.Millisecond
	timeInAList   = "2006-01-02T15:04:05.000Z"
	refusedByTest = `<Error><Code>LimitOfTheTest</Code><Message>The test does not send this request.</Message></Error>`

	aGET      = "GET"
	aKnownGET = "GET with If-None-Match"
	aPUT      = "PUT"
	aDELETE   = "DELETE"
	aLIST     = "LIST"
)

var (
	small = flag.Bool("small", false, "TestStorage sends at most 100 requests to the storage")

	allKinds    = []string{aGET, aKnownGET, aPUT, aDELETE, aLIST}
	writtenAt   = regexp.MustCompile(`<LastModified>([^<]+)</LastModified>`)
	codeInReply = regexp.MustCompile(`<Code>([A-Za-z0-9.]{1,64})</Code>`)
)

type smallStep struct {
	name  string
	kinds map[string]int
}

type meter struct {
	limit int
	send  func(r lab.Request, wrongSecret bool) (lab.Reply, error)

	mutex       sync.Mutex
	used        int
	live        map[string]bool
	steps       []smallStep
	answers     map[string]map[string]int
	wrongSecret bool
	older       bool
	removes     bool
	closed      bool
	stopped     bool
}

func kindOf(r lab.Request) string {
	switch {
	case r.Object == "":
		return aLIST
	case r.Method == http.MethodGet && r.Header.Get("If-None-Match") != "":
		return aKnownGET
	}
	return r.Method
}

func (m *meter) pass(r lab.Request) (lab.Reply, error) {
	wrongSecret, allowed := m.take(r)
	if !allowed {
		return lab.Reply{Status: http.StatusForbidden, Header: http.Header{"Content-Type": {"application/xml"}}, Body: []byte(refusedByTest)}, nil
	}
	reply, err := m.send(r, wrongSecret)
	return m.note(r, reply, err), err
}

func (m *meter) take(r lab.Request) (wrongSecret, allowed bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	kind, forDeletion := kindOf(r), 0
	if !m.removes {
		forDeletion = len(m.live) + kept
		if kind == aPUT && !m.live[r.Object] {
			forDeletion++
		}
	}
	if m.closed || m.used+1+forDeletion > m.limit {
		m.stopped = true
		return false, false
	}
	m.used++
	m.steps[len(m.steps)-1].kinds[kind]++
	if kind == aPUT {
		m.live[r.Object] = true
	}
	return m.wrongSecret, true
}

func (m *meter) note(r lab.Request, reply lab.Reply, err error) lab.Reply {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	kind, text := kindOf(r), "no answer"
	if err == nil {
		text = fmt.Sprint(reply.Status)
		if code := codeInReply.FindSubmatch(reply.Body); code != nil && reply.Status >= 300 {
			text += " " + string(code[1])
		}
	}
	if m.answers[kind] == nil {
		m.answers[kind] = map[string]int{}
	}
	m.answers[kind][text]++
	if kind == aDELETE && (reply.Status/100 == 2 || reply.Status == http.StatusNotFound) {
		delete(m.live, r.Object)
	}
	if kind == aLIST && m.older {
		reply.Body = writtenAt.ReplaceAllFunc(reply.Body, elevenMinutesOlder)
	}
	return reply
}

func elevenMinutesOlder(element []byte) []byte {
	at, err := time.Parse(time.RFC3339, string(writtenAt.FindSubmatch(element)[1]))
	if err != nil {
		return element
	}
	return []byte("<LastModified>" + at.UTC().Add(-olderThanFiles).Format(timeInAList) + "</LastModified>")
}

func (m *meter) set(change func()) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	change()
}

func (m *meter) step(name string) {
	m.set(func() { m.steps = append(m.steps, smallStep{name, map[string]int{}}) })
}

func (m *meter) hasStopped() bool {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.stopped
}

func (p place) sender(roots *x509.CertPool) func(lab.Request, bool) (lab.Reply, error) {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	web := &http.Transport{
		Protocols: protocols, TLSClientConfig: &tls.Config{RootCAs: roots}, TLSHandshakeTimeout: connectLimit,
		DisableKeepAlives: true, DisableCompression: true,
	}
	endpoint, _ := url.Parse(p.settings["endpoint"])
	return func(r lab.Request, wrongSecret bool) (lab.Reply, error) {
		ctx, stop := context.WithTimeout(context.Background(), fileLimit)
		defer stop()
		request, err := p.signed(ctx, r, *endpoint, wrongSecret)
		if err != nil {
			return lab.Reply{}, err
		}
		answer, err := web.RoundTrip(request)
		if err != nil {
			return lab.Reply{}, err
		}
		defer answer.Body.Close()
		body, err := io.ReadAll(answer.Body)
		return lab.Reply{Status: answer.StatusCode, Header: answer.Header, Body: body}, err
	}
}

func (p place) signed(ctx context.Context, r lab.Request, endpoint url.URL, wrongSecret bool) (*http.Request, error) {
	target := *r.URL
	target.Scheme, target.Host = endpoint.Scheme, endpoint.Host
	request, err := http.NewRequestWithContext(ctx, r.Method, target.String(), bytes.NewReader(r.Body))
	if err != nil {
		return nil, err
	}
	request.Header = r.Header.Clone()
	for _, name := range []string{"Authorization", "X-Amz-Date", "X-Amz-Security-Token", "Content-Length"} {
		request.Header.Del(name)
	}
	key := p.key
	if wrongSecret {
		key.SecretAccessKey = strings.Repeat("x", len(key.SecretAccessKey))
	}
	signer := v4.NewSigner(func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true })
	return request, signer.SignHTTP(ctx, key, request, r.Header.Get("X-Amz-Content-Sha256"), "s3", p.settings["region"], time.Now())
}

type smallRun struct {
	*proof
	meter    *meter
	settings lab.Settings
	manager  *lab.Manager
	nodes    []*lab.Node
	owner    lab.App
	lock     string
}

func (p *proof) smallRun(limit int, roots *x509.CertPool) *meter {
	m := &meter{limit: limit, send: p.place.sender(roots), live: map[string]bool{}, answers: map[string]map[string]int{}}
	gate := p.lab.NewGateTo("small", m.pass)
	settings := p.lab.Storage.WithoutGate()
	settings["endpoint"], settings["bucket"], settings["folder"] = gate.URL, p.place.settings["bucket"], p.folder+"/p2p"
	through := place{map[string]string{"endpoint": gate.URL, "region": "auto", "bucket": p.place.settings["bucket"]}, aws.Credentials{AccessKeyID: "test", SecretAccessKey: "test"}}
	p.bucket = through.open(p.folder, p.lab.Authority.Roots)
	r := &smallRun{proof: p, meter: m, settings: lab.Settings{"bundle": settings}}
	defer r.finish()
	r.step("The storage alone", r.storageAlone)
	r.step("`p2p-m init`", r.install)
	r.step("p2p-m starts, and releases the first bundle", r.firstBundle)
	r.step("A node starts, and decides with this bundle", r.firstDecision)
	r.step("The node looks again, and nothing is new", r.lookAgain)
	r.step("One entry changes, and p2p-m releases it", r.change)
	r.step("The node gets the change, and decides by it", r.changeArrives)
	r.step("p2p-m cleans the storage", r.clean)
	r.step("A new node starts, and decides with what is left", func() { r.newNode("later"); r.decides("2", "true") })
	r.step("The test lists what is left", r.whatIsLeft)
	return m
}

func (r *smallRun) step(name string, work func()) {
	r.Helper()
	r.meter.step(name)
	work()
	if r.meter.hasStopped() {
		r.Fatalf("%s: the test did not send every request of this step", name)
	}
}

func (r *smallRun) finish() {
	m := r.meter
	for _, program := range r.programs() {
		if program.Running() {
			program.Kill()
		}
	}
	if m.hasStopped() {
		r.Errorf("The test stopped before it sent more than %d requests.", m.limit)
	}
	m.step("The test deletes everything")
	m.set(func() { m.removes, m.older, m.wrongSecret, r.used = true, false, false, m.used > 0 })
	time.Sleep(oneWriteEach)
	r.remove()
	m.set(func() { m.closed = true })
	r.report()
}

func (r *smallRun) programs() []*lab.Program {
	var programs []*lab.Program
	if r.manager != nil {
		programs = append(programs, r.manager.Program)
	}
	for _, n := range r.nodes {
		programs = append(programs, n.Program)
	}
	return programs
}

func (r *smallRun) report() {
	verdict := "Every answer was right for p2p."
	if r.Failed() {
		verdict = "This run FAILED. The lines above the tables say why."
	}
	var steps, answers strings.Builder
	for _, step := range r.meter.steps {
		all := 0
		for _, count := range step.kinds {
			all += count
		}
		fmt.Fprintf(&steps, "| %s | %s | %d |\n", step.name, countsOf(step.kinds), all)
	}
	for _, kind := range allKinds {
		fmt.Fprintf(&answers, "| %s | %s |\n", kind, countsOf(r.meter.answers[kind]))
	}
	r.print(fmt.Sprintf("\n**Requests to %s**\n\n| Step | Requests | Sum |\n|---|---|---|\n%s| All, of at most %d | | %d |\n\n**All answers**\n\n| Request | Answers |\n|---|---|\n%s\n%s\n\n",
		r.kind, steps.String(), r.meter.limit, r.meter.used, answers.String(), verdict))
}

func countsOf(counts map[string]int) string {
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		parts = append(parts, fmt.Sprintf("%d x %s", counts[name], name))
	}
	return strings.Join(parts, ", ")
}

func (r *smallRun) need(name string, a answer, allowed ...string) answer {
	r.Helper()
	if !slices.Contains(allowed, a.meaning()) {
		r.Fatalf("%s: the answer is %s, and p2p needs %s here", name, a.text(), strings.Join(allowed, " or "))
	}
	return a
}

func (r *smallRun) storageAlone() {
	const name = "object"
	b := r.bucket
	one, two := []byte("one"), []byte("two")
	_, listed, _ := b.list("")
	r.need("The first list", listed, written)
	r.need("PUT of a new object", b.put(name, one), written)
	first := r.need("GET", b.get(name, ""), written)
	r.check(bytes.Equal(first.body, one) && first.etag != "", "the GET has other bytes than the PUT, or no ETag")
	r.need("GET with the ETag that is known", b.get(name, first.etag), same)
	time.Sleep(oneWriteEach)
	r.need("PUT of another content", b.put(name, two), written)
	second := r.need("GET with the ETag of the old content", b.get(name, first.etag), written)
	r.check(bytes.Equal(second.body, two) && second.etag != first.etag, "a GET directly after a PUT does not give the new object")
	r.meter.set(func() { r.meter.wrongSecret = true })
	r.need("GET with a wrong secret", b.get(name, ""), keyRefused)
	r.meter.set(func() { r.meter.wrongSecret = false })
	time.Sleep(oneWriteEach)
	r.need("DELETE", b.delete(name), written, noContent)
	r.need("GET of a missing object", b.get(name, ""), noObject)
	r.need("DELETE of a missing object", b.delete(name), written, noContent, noObject)
}

func (r *smallRun) install() {
	r.manager = r.lab.NewManager("manage", r.settings)
	r.manager.WithoutSchedule()
	r.manager.Init()
}

func (r *smallRun) firstBundle() {
	m := r.manager
	m.Start()
	r.owner = m.NewApp("owner")
	r.lock = m.NewLock(r.owner.Secret, "Bills")
	m.Publish(r.owner.Secret, r.lock, "Admins.", admins, false)
	m.Fill(r.owner.Secret, r.lock, 1, "roles", role("1", "admin"), role("2", "helper"), role("3", "helper"))
	m.Switch(r.owner.Secret, r.lock, 1)
	m.Release()
}

func (r *smallRun) decides(caller, output string) {
	r.Helper()
	n := r.nodes[len(r.nodes)-1]
	if health, err := n.Health(); err != nil || health.Bundle != r.manager.Newest() {
		r.Fatalf("the node has the bundle %s, wanted %s (%v). Its problems: %q", health.Bundle, r.manager.Newest(), err, health.Problems)
	}
	if answer := n.Ask(r.owner.Pass, ask(r.lock, "current", caller)); answer.Output() != output {
		r.Fatalf("the node decides %d %s for the caller %s, wanted %s", answer.Status, answer.Body, caller, output)
	}
}

func (r *smallRun) firstDecision() {
	r.newNode("node")
	r.decides("1", "true")
	r.decides("2", "false")
}

func (r *smallRun) newNode(name string) {
	n := r.lab.NewNode(name, r.settings)
	r.nodes = append(r.nodes, n)
	n.WithoutSchedule()
	n.Start()
}

func (r *smallRun) look() {
	r.Helper()
	time.Sleep(betweenLooks)
	if answer := r.nodes[0].CallLocal(lab.PullBundle); answer.Status != http.StatusOK {
		r.Fatalf("a look of the node ends with %d %s", answer.Status, answer.Body)
	}
}

func (r *smallRun) lookAgain() {
	before := r.meter.count(aKnownGET)
	r.look()
	if looks := r.meter.count(aKnownGET) - before; looks != 1 {
		r.Fatalf("one look of the node sent %d GETs with If-None-Match", looks)
	}
}

func (m *meter) count(kind string) int {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	all := 0
	for _, step := range m.steps {
		all += step.kinds[kind]
	}
	return all
}

func (r *smallRun) change() {
	r.manager.Change(r.owner.Secret, r.lock, 1, "roles", lab.Change{
		Revision: r.manager.Revision(r.owner.Secret, r.lock, 1, "roles"), Put: []lab.Entry{role("2", "admin")},
	})
	r.manager.Release()
}

func (r *smallRun) changeArrives() {
	r.look()
	r.decides("2", "true")
	r.decides("3", "false")
}

func (r *smallRun) clean() {
	before := r.meter.count(aDELETE)
	r.meter.set(func() { r.meter.older = true })
	r.manager.CleanNow()
	r.meter.set(func() { r.meter.older = false })
	if r.meter.count(aDELETE) == before {
		r.Fatal("p2p-m deleted no file of the old bundle")
	}
}

func (r *smallRun) whatIsLeft() {
	found, listed, err := r.bucket.list("")
	r.need("A list at the end", listed, written)
	r.meter.mutex.Lock()
	defer r.meter.mutex.Unlock()
	left := map[string]bool{}
	for name := range found {
		left[r.folder+"/"+name] = true
	}
	if err != nil || !maps.Equal(left, r.meter.live) {
		r.Fatalf("the storage has the objects %q (%v), wanted %q", slices.Sorted(maps.Keys(left)), err, slices.Sorted(maps.Keys(r.meter.live)))
	}
}

type stopper struct{ listener }

func (s *stopper) Fatal(arguments ...any) {
	s.listener.Fatal(arguments...)
	runtime.Goexit()
}

func (s *stopper) Failed() bool { return s.heard.Len() > 0 }

type counter struct {
	mutex sync.Mutex
	kinds map[string]int
	hosts map[string]bool
}

func newCounter() *counter { return &counter{kinds: map[string]int{}, hosts: map[string]bool{}} }

func (c *counter) rule(r lab.Request) lab.Act {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.kinds[kindOf(r)]++
	c.hosts[r.Host] = true
	return lab.Act{}
}

func (c *counter) sum() (all int) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	for _, count := range c.kinds {
		all += count
	}
	return all
}

func countedRun(t, tb testing.TB, limit int, sent *counter) (used int) {
	p := newProof(tb)
	p.lab = lab.New(p)
	gate := p.lab.Storage.NewGate("counter")
	gate.Set(sent.rule)
	p.at(placeAt(tb, p.lab, gate.URL), testServer)
	defer func() {
		if left := lab.Files(filepath.Join(p.lab.Storage.Folder, lab.Bundles)); len(left) > 0 {
			t.Errorf("with the limit %d, %d objects stay in the storage", limit, len(left))
		}
		if hosts := slices.Collect(maps.Keys(sent.hosts)); sent.sum() > 0 && !slices.Equal(hosts, []string{strings.TrimPrefix(gate.URL, "https://")}) {
			t.Errorf("the requests are for the hosts %q", hosts)
		}
	}()
	return p.smallRun(limit, p.lab.Authority.Roots).used
}

func TestSmallStorage(t *testing.T) {
	t.Parallel()
	sent := newCounter()
	used := countedRun(t, t, smallLimit, sent)
	if used != sent.sum() || used > smallLimit {
		t.Errorf("the test counts %d requests, and the storage got %d (%v)", used, sent.sum(), sent.kinds)
	}
	for _, kind := range allKinds {
		if sent.kinds[kind] == 0 {
			t.Errorf("the storage got no %s", kind)
		}
	}
	t.Run("stops", func(t *testing.T) {
		for _, limit := range []int{kept, 2 * kept, used / 3, used / 2, used - 1} {
			t.Run(fmt.Sprint(limit), func(t *testing.T) {
				t.Parallel()
				stopsAt(t, limit)
			})
		}
	})
}

func stopsAt(t *testing.T, limit int) {
	heard := &stopper{listener{TB: t}}
	sent := newCounter()
	done := make(chan bool)
	go func() {
		defer close(done)
		countedRun(t, heard, limit, sent)
	}()
	<-done
	text := heard.heard.String()
	if wanted := fmt.Sprintf("The test stopped before it sent more than %d requests.", limit); !strings.Contains(text, wanted) {
		t.Errorf("with the limit %d, the test says %s", limit, text)
	}
	if sent.sum() > limit {
		t.Errorf("with the limit %d, the storage got %d requests", limit, sent.sum())
	}
}
