package lab

import (
	"crypto/tls"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	Environment = "dev"
	publicPort  = 23443
	localPort   = 23081
	otherPort   = 23900
)

type Lab struct {
	Folder     string
	Authority  *Authority
	Storage    *Storage
	Receiver   *Receiver
	SigningKey string
	CheckKey   string
	Processors int
	Watch      func(address string, call Call, answer Answer)

	t       testing.TB
	client  *http.Client
	network string
	used    int
	starts  chan func()
	owners  sync.Map
}

func New(t testing.TB) *Lab {
	t.Helper()
	l := &Lab{
		t: t, Folder: t.TempDir(), Processors: 4, starts: make(chan func()),
		network: fmt.Sprintf("127.%d.%d.", 1+rand.IntN(254), rand.IntN(256)),
	}
	go l.startPrograms()
	t.Cleanup(func() { close(l.starts) })
	l.Authority = newAuthority(l, "authority")
	l.client = &http.Client{
		Timeout: longestCall,
		Transport: &http.Transport{
			TLSClientConfig:     &tls.Config{RootCAs: l.Authority.Roots},
			DisableCompression:  true,
			MaxIdleConnsPerHost: 64,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Cleanup(l.client.CloseIdleConnections)
	l.CheckKey = strings.TrimSpace(l.Tool("", "signing-key", "--out", l.path("signing-key")))
	l.SigningKey = l.readLine("signing-key")
	l.Storage = newStorage(l)
	l.Receiver = newReceiver(l)
	return l
}

func (l *Lab) startPrograms() {
	runtime.LockOSThread()
	for start := range l.starts {
		start()
	}
}

func (l *Lab) path(parts ...string) string {
	return filepath.Join(append([]string{l.Folder}, parts...)...)
}

func (l *Lab) OwnerOf(credential string) string {
	app, _ := l.owners.Load(credential)
	id, _ := app.(string)
	return id
}

func (l *Lab) address() string {
	l.used++
	if l.used > 254 {
		l.t.Fatal("this lab has no address left")
	}
	return fmt.Sprint(l.network, l.used)
}

func (l *Lab) Write(name, content string) string {
	path := l.path(name)
	l.must(os.WriteFile(path, []byte(content), 0o600))
	return path
}

func (l *Lab) readLine(name string) string {
	content, err := os.ReadFile(l.path(name))
	l.must(err)
	return strings.TrimSuffix(string(content), "\n")
}

func (l *Lab) must(err error) {
	if err != nil {
		l.t.Helper()
		l.t.Fatal(err)
	}
}

func Until(limit time.Duration, done func() bool) bool {
	const pause = 50 * time.Millisecond
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(pause) {
		if done() {
			return true
		}
	}
	return done()
}
