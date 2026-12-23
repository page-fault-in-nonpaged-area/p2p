package main

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"log"
	"math"
	"syscall"
	"time"
	"unsafe"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/tally"
)

const longestWait = int64(30 * time.Second)

type worker struct {
	number, count int
	poll          int
	list          []prepared
	next          int
	all           []*connection
	byFD          map[int32]*connection
	times, late   []uint32
	idle          int64
	unsent, wrong int
	example       string
	tally         tally.Tally
}

var epoch = time.Now()

func now() int64 { return int64(time.Since(epoch)) }

func newWorker(number, count, connections int, address string, settings *tls.Config, list []prepared) *worker {
	poll, err := syscall.EpollCreate1(0)
	check(err)
	w := &worker{number: number, count: count, poll: poll, list: list, next: number * len(list) / count, byFD: map[int32]*connection{},
		times: make([]uint32, 0, 1<<22), late: make([]uint32, 0, 1<<22)}
	for range connections {
		c := connect(address, settings)
		fd := c.socket.fd
		check(syscall.EpollCtl(poll, syscall.EPOLL_CTL_ADD, fd, &syscall.EpollEvent{Events: syscall.EPOLLIN, Fd: int32(fd)}))
		w.all, w.byFD[int32(fd)] = append(w.all, c), c
	}
	return w
}

func (w *worker) send(c *connection, from int64) {
	number := w.next % len(w.list)
	w.next++
	c.send(w.list[number].wire, number, from)
}

func (w *worker) run(start, end int64, rate float64, quota int) {
	w.times, w.late, w.idle, w.unsent, w.wrong = w.times[:0], w.late[:0], 0, 0, 0
	for now() < start {
	}
	due := func(n int) int64 { return start + int64((float64(n*w.count+w.number))*1e9/rate) }
	sent, waiting := 0, 0
	more := func(t int64) bool { return t < end && (quota == 0 || sent < quota) }
	if rate == 0 {
		for _, c := range w.all {
			w.send(c, now())
			sent, waiting = sent+1, waiting+1
		}
	}
	var events [16]syscall.EpollEvent
	for last := now(); more(last) || waiting > 0; {
		worked := false
		for rate > 0 && last < end && due(sent) <= last {
			c := w.free()
			if c == nil {
				break
			}
			from := due(sent)
			w.late = append(w.late, short(now()-max(from, c.free)))
			w.send(c, from)
			sent, waiting, worked = sent+1, waiting+1, true
		}
		n, _, _ := syscall.RawSyscall6(syscall.SYS_EPOLL_WAIT, uintptr(w.poll), uintptr(unsafe.Pointer(&events[0])), uintptr(len(events)), 0, 0, 0)
		for _, event := range events[:max(int(n), 0)] {
			c := w.byFD[event.Fd]
			status, body, complete := c.receive()
			if !complete {
				continue
			}
			done := now()
			w.judge(c, status, body)
			c.busy, c.free = false, done
			waiting, worked = waiting-1, true
			if rate > 0 || done < end {
				w.times = append(w.times, short(done-c.from))
			}
			if rate == 0 && more(done) {
				w.send(c, done)
				sent, waiting = sent+1, waiting+1
			}
		}
		t := now()
		if !worked {
			w.idle += t - last
		}
		last = t
		if last > end+longestWait {
			log.Fatal("answers are missing 30 seconds after the end")
		}
	}
	for ; rate > 0 && due(sent) < end; sent++ {
		w.unsent++
	}
}

func (w *worker) free() *connection {
	for _, c := range w.all {
		if !c.busy {
			return c
		}
	}
	return nil
}

func (w *worker) judge(c *connection, status, body []byte) {
	want := w.list[c.question].want
	id, matches := question.Matches(body, want)
	if string(status) == "200" && matches {
		w.tally.Add(id)
		return
	}
	if _, rest, found := bytes.Cut(body, []byte(`"decision_id":"`)); found {
		id, _, _ := bytes.Cut(rest, []byte(`"`))
		w.tally.Add(id)
	}
	w.wrong++
	w.example = fmt.Sprintf("got %s %s, want %q", status, body, want)
}

func short(nanoseconds int64) uint32 {
	return uint32(min(max(nanoseconds, 0), math.MaxUint32))
}
