package main

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

type socket struct{ fd int }

func (s socket) Read(into []byte) (int, error) {
	n, _, code := syscall.RawSyscall(syscall.SYS_READ, uintptr(s.fd), uintptr(unsafe.Pointer(&into[0])), uintptr(len(into)))
	switch {
	case code == syscall.EAGAIN || code == syscall.EINTR:
		return 0, os.ErrDeadlineExceeded
	case code != 0:
		return 0, code
	case n == 0:
		return 0, io.EOF
	}
	return int(n), nil
}

func (s socket) Write(from []byte) (int, error) {
	for sent := 0; sent < len(from); {
		n, _, code := syscall.RawSyscall(syscall.SYS_WRITE, uintptr(s.fd), uintptr(unsafe.Pointer(&from[sent])), uintptr(len(from)-sent))
		if code == 0 {
			sent += int(n)
		} else if code != syscall.EAGAIN && code != syscall.EINTR {
			return sent, code
		}
	}
	return len(from), nil
}

func (s socket) Close() error                     { return syscall.Close(s.fd) }
func (s socket) LocalAddr() net.Addr              { return nil }
func (s socket) RemoteAddr() net.Addr             { return nil }
func (s socket) SetDeadline(time.Time) error      { return nil }
func (s socket) SetReadDeadline(time.Time) error  { return nil }
func (s socket) SetWriteDeadline(time.Time) error { return nil }

type connection struct {
	socket   socket
	tls      *tls.Conn
	busy     bool
	from     int64
	free     int64
	question int
	filled   int
	buffer   [8192]byte
}

func connect(address string, settings *tls.Config) *connection {
	target, err := net.ResolveTCPAddr("tcp4", address)
	check(err)
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	check(err)
	check(syscall.Connect(fd, &syscall.SockaddrInet4{Port: target.Port, Addr: [4]byte(target.IP.To4())}))
	check(syscall.SetsockoptInt(fd, syscall.IPPROTO_TCP, syscall.TCP_NODELAY, 1))
	c := &connection{socket: socket{fd}}
	c.tls = tls.Client(c.socket, settings)
	check(c.tls.Handshake())
	check(syscall.SetNonblock(fd, true))
	return c
}

func (c *connection) send(wire []byte, question int, from int64) {
	c.busy, c.from, c.question, c.filled = true, from, question, 0
	if _, err := c.tls.Write(wire); err != nil {
		log.Fatal("write: ", err)
	}
}

var (
	endOfHead  = []byte("\r\n\r\n")
	lengthName = []byte("\r\nContent-Length: ")
)

func (c *connection) receive() (status, body []byte, complete bool) {
	n, err := c.tls.Read(c.buffer[c.filled:])
	c.filled += n
	if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		log.Fatalf("read: %v after %q", err, c.buffer[:c.filled])
	}
	data := c.buffer[:c.filled]
	head := bytes.Index(data, endOfHead)
	if head < 0 {
		return nil, nil, false
	}
	_, after, found := bytes.Cut(data[:head+2], lengthName)
	if !found {
		log.Fatalf("an answer without a length: %q", data)
	}
	digits, _, _ := bytes.Cut(after, endOfHead[:2])
	length, err := strconv.Atoi(string(digits))
	check(err)
	body = data[head+len(endOfHead):]
	return data[9:12], body, len(body) >= length
}
