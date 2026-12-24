package lab

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"sync"
)

type Receiver struct {
	Gate *Gate

	lab       *Lab
	token     string
	tokenFile string
	mutex     sync.Mutex
	bodies    map[string][]byte
}

func newReceiver(l *Lab) *Receiver {
	r := &Receiver{lab: l, bodies: map[string][]byte{}}
	r.NewToken()
	r.Gate = l.NewGateTo("receiver", r.take)
	return r
}

func (r *Receiver) NewToken() (token, file string) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.token = "token-" + rand.Text()
	r.tokenFile = r.lab.Write("records-token", r.token+"\n")
	return r.token, r.tokenFile
}

func (r *Receiver) take(request Request) (Reply, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if request.Header.Get("Authorization") != "Bearer "+r.token {
		return Reply{Status: http.StatusUnauthorized}, nil
	}
	r.bodies[request.Bucket] = append(r.bodies[request.Bucket], request.Body...)
	return Reply{Status: http.StatusNoContent}, nil
}

func (r *Receiver) Text(name string) []byte {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return bytes.Clone(r.bodies[name])
}

func (r *Receiver) Records(name string) []map[string]any {
	r.lab.t.Helper()
	var records []map[string]any
	for line := range bytes.Lines(r.Text(name)) {
		var record map[string]any
		r.lab.must(json.Unmarshal(line, &record))
		records = append(records, record)
	}
	return records
}
