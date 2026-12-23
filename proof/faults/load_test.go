package faults

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const stepsOfATime = 16

type tally struct {
	mutex    sync.Mutex
	counts   map[class]int64
	examples map[class]string
	seen     map[versions]bool
	floor    versions
	times    [stepsOfATime * 32]int64
	ids      map[string]bool
	longest  time.Duration
	passed   int64
	again    int64
}

func newTally() *tally {
	return &tally{counts: map[class]int64{}, examples: map[class]string{}, seen: map[versions]bool{}, ids: map[string]bool{}}
}

type reply struct {
	id       string
	again    bool
	versions versions
	class    class
	text     string
}

func (t *tally) now() versions {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return t.floor
}

func (t *tally) startAgainFrom(floor versions) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.floor = floor
}

func (t *tally) add(r reply, floor versions, took time.Duration) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if r.class == answered {
		if r.versions.before(floor) {
			r.class, r.text = wrong, fmt.Sprintf("the answers go back from %+v: %s", floor, r.text)
		} else {
			t.floor = t.floor.highest(r.versions)
			t.seen[r.versions.ofPolicyAndData()] = true
			t.times[min(stepOf(took), len(t.times)-1)]++
			t.longest = max(t.longest, took)
		}
	}
	if r.id != "" && t.ids != nil {
		t.ids[r.id] = true
	}
	if r.again {
		t.again++
	}
	t.counts[r.class]++
	if t.examples[r.class] == "" && r.class != answered {
		t.examples[r.class] = r.text
	}
}

func (t *tally) countPassed() {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.passed++
}

func stepOf(took time.Duration) int {
	return int(math.Log2(max(1, float64(took.Microseconds()))) * stepsOfATime)
}

func (t *tally) within(share float64) time.Duration {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	passed, wanted := int64(0), int64(math.Ceil(share*float64(t.counts[answered])))
	for step, count := range t.times {
		if passed += count; passed >= wanted {
			return time.Duration(math.Exp2(float64(step+1)/stepsOfATime)) * time.Microsecond
		}
	}
	return math.MaxInt64
}

func (t *tally) all() map[class]int64 {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return maps.Clone(t.counts)
}

func (t *tally) versions() int {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return len(t.seen)
}

func (t *tally) decisions() map[string]bool {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return maps.Clone(t.ids)
}

type connection struct {
	address  string
	settings *tls.Config
	open     net.Conn
	reader   *bufio.Reader
}

func newConnection(address string, roots *x509.CertPool) *connection {
	host, _, _ := net.SplitHostPort(address)
	return &connection{address: address, settings: &tls.Config{RootCAs: roots, ServerName: host}}
}

func (c *connection) close() {
	if c.open != nil {
		c.open.Close()
		c.open = nil
	}
}

func (c *connection) ask(wire []byte, until time.Time) (status int, body []byte, again bool, err error) {
	wasOpen := c.open != nil
	status, body, err = c.try(wire, until)
	if err != nil && wasOpen && !isLate(err) && time.Now().Before(until) {
		again = true
		status, body, err = c.try(wire, until)
	}
	return status, body, again, err
}

func isLate(err error) bool {
	return errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
}

func (c *connection) try(wire []byte, until time.Time) (status int, body []byte, err error) {
	defer func() {
		if err != nil {
			c.close()
		}
	}()
	if c.open == nil {
		ctx, cancel := context.WithDeadline(context.Background(), until)
		defer cancel()
		dialer := tls.Dialer{Config: c.settings}
		if c.open, err = dialer.DialContext(ctx, "tcp", c.address); err != nil {
			c.open = nil
			return 0, nil, err
		}
		c.reader = bufio.NewReader(c.open)
	}
	c.open.SetDeadline(until)
	if _, err := c.open.Write(wire); err != nil {
		return 0, nil, err
	}
	answer, err := http.ReadResponse(c.reader, nil)
	if err != nil {
		return 0, nil, err
	}
	body, err = io.ReadAll(answer.Body)
	if err == nil && answer.Close {
		c.close()
	}
	return answer.StatusCode, body, err
}

func written(path, pass, contentType string, body []byte) []byte {
	var wire bytes.Buffer
	fmt.Fprintf(&wire, "POST %s HTTP/1.1\r\nHost: node\r\nContent-Type: application/json\r\n", path)
	if pass != "" {
		fmt.Fprintf(&wire, "Authorization: Bearer %s\r\n", pass)
	}
	if contentType != "" {
		fmt.Fprintf(&wire, "Content-Encoding: %s\r\n", contentType)
	}
	fmt.Fprintf(&wire, "Content-Length: %d\r\n\r\n", len(body))
	wire.Write(body)
	return wire.Bytes()
}

type load struct {
	system      system
	roots       *x509.CertPool
	rate        float64
	connections int
	limit       time.Duration
	question    func(number int64) question
	tally       *tally
	main        *tally
}

func (l load) begin() (end func()) {
	const forever = math.MaxInt64
	var next, until atomic.Int64
	until.Store(forever)
	start := time.Now()
	var group sync.WaitGroup
	for range l.connections {
		group.Go(func() {
			c := newConnection(l.system.program().PublicAddress(), l.roots)
			defer c.close()
			for {
				number := next.Add(1) - 1
				due := time.Since(start)
				if l.rate > 0 {
					due = time.Duration(float64(number) / l.rate * float64(time.Second))
				}
				for time.Until(start.Add(due)) > 0 && int64(due) < until.Load() {
					time.Sleep(min(time.Until(start.Add(due)), 100*time.Millisecond))
				}
				if int64(due) >= until.Load() {
					return
				}
				l.one(c, l.question(number), start.Add(due))
			}
		})
	}
	return sync.OnceFunc(func() {
		until.Store(int64(time.Since(start)))
		group.Wait()
	})
}

func (l load) one(c *connection, q question, due time.Time) reply {
	const longestWait = 4
	floor, until := l.tally.now(), due.Add(l.limit)
	r := reply{class: unsent, text: "no connection was free in time"}
	if time.Since(due) < l.limit/longestWait {
		status, body, again, err := c.ask(l.system.wire(q), until)
		switch {
		case isLate(err):
			r = reply{class: late, text: err.Error()}
		case err != nil:
			r = reply{class: broken, text: err.Error()}
		default:
			r = l.system.judge(q, status, body)
			r.text = fmt.Sprintf("%+v gives %d %.600s", q, status, body)
		}
		r.again = again
	}
	if l.main != nil && r.class == answered && r.versions.mark < l.main.now().mark {
		l.tally.countPassed()
	}
	l.tally.add(r, floor, time.Since(due))
	return r
}
