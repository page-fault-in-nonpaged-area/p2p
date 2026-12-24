package lab

import (
	"bytes"
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Gate struct {
	URL string

	pass  func(request Request) (Reply, error)
	mutex sync.Mutex
	rule  Rule
}

type Request struct {
	Method, Bucket, Object string
	Host                   string
	URL                    *url.URL
	Header                 http.Header
	Body                   []byte

	original *http.Request
}

type Reply struct {
	Status int
	Header http.Header
	Body   []byte
}

type Rule func(request Request) Act

type Act struct {
	Wait   time.Duration
	Drop   bool
	Lose   bool
	Status int
	Change func(reply *Reply)
}

func (l *Lab) NewGate(name, target string) *Gate {
	client := &http.Client{
		Timeout: time.Minute,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: l.Authority.Roots}, DisableCompression: true, MaxIdleConnsPerHost: 64,
		},
	}
	l.t.Cleanup(client.CloseIdleConnections)
	host := strings.TrimPrefix(target, "https://")
	return l.NewGateTo(name, func(r Request) (Reply, error) { return r.forward(client, host) })
}

func (l *Lab) NewGateTo(name string, pass func(Request) (Reply, error)) *Gate {
	address := l.address()
	at := net.JoinHostPort(address, strconv.Itoa(otherPort))
	g := &Gate{URL: "https://" + at, pass: pass}
	listener, err := net.Listen("tcp", at)
	l.must(err)
	server := &http.Server{
		Handler: http.HandlerFunc(g.serve), TLSConfig: l.Authority.serverConfig(name, address),
		TLSNextProto: noHTTP2, ErrorLog: log.New(io.Discard, "", 0),
	}
	go server.ServeTLS(listener, "", "")
	l.t.Cleanup(func() { server.Close() })
	return g
}

func (g *Gate) Set(rule Rule) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.rule = rule
}

func (g *Gate) Open() {
	g.Set(nil)
}

func (g *Gate) Cut() {
	g.Set(func(Request) Act { return Act{Drop: true} })
}

func (r Request) Root() bool {
	return strings.HasSuffix(r.Object, "/root")
}

func (g *Gate) act(request Request) Act {
	g.mutex.Lock()
	rule := g.rule
	g.mutex.Unlock()
	if rule == nil {
		return Act{}
	}
	return rule(request)
}

func (g *Gate) serve(w http.ResponseWriter, original *http.Request) {
	body, err := io.ReadAll(original.Body)
	if err != nil {
		panic(http.ErrAbortHandler)
	}
	bucket, object, _ := strings.Cut(strings.TrimPrefix(original.URL.Path, "/"), "/")
	request := Request{Method: original.Method, Bucket: bucket, Object: object, Host: original.Host, URL: original.URL, Header: original.Header, Body: body, original: original}
	act := g.act(request)
	select {
	case <-time.After(act.Wait):
	case <-original.Context().Done():
	}
	if act.Drop {
		panic(http.ErrAbortHandler)
	}
	reply := Reply{Status: act.Status}
	if act.Status == 0 {
		if reply, err = g.pass(request); err != nil || act.Lose {
			panic(http.ErrAbortHandler)
		}
	}
	if act.Change != nil {
		act.Change(&reply)
	}
	reply.write(w)
}

func (r Reply) write(w http.ResponseWriter) {
	for name, values := range r.Header {
		if name != "Content-Length" && name != "Connection" {
			w.Header()[name] = values
		}
	}
	if r.Status != http.StatusNoContent && r.Status != http.StatusNotModified {
		w.Header().Set("Content-Length", strconv.Itoa(len(r.Body)))
	}
	w.WriteHeader(r.Status)
	w.Write(r.Body)
}

func (r Request) forward(client *http.Client, target string) (Reply, error) {
	copied := r.original.Clone(r.original.Context())
	copied.URL.Scheme, copied.URL.Host, copied.RequestURI = "https", target, ""
	copied.Body, copied.ContentLength = io.NopCloser(bytes.NewReader(r.Body)), int64(len(r.Body))
	answer, err := client.Do(copied)
	if err != nil {
		return Reply{}, err
	}
	defer answer.Body.Close()
	body, err := io.ReadAll(answer.Body)
	return Reply{Status: answer.StatusCode, Header: answer.Header, Body: body}, err
}
