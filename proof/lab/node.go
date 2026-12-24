package lab

import (
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
)

const (
	PullBundle  = "/v1/bundle/pull"
	SendRecords = "/v1/records/send"
	followLimit = 30 * time.Second
)

type Node struct {
	*Program
	Admin   string
	Storage *Gate
}

type Question struct {
	Lock    string         `json:"lock"`
	Version any            `json:"version"`
	Caller  string         `json:"caller"`
	Facts   map[string]any `json:"facts,omitempty"`
}

func (l *Lab) NewNode(name string, others Settings) *Node {
	l.t.Helper()
	n := l.newNode(name)
	n.Storage = l.Storage.newGate(name)
	n.configure(Settings{
		"poll_interval": "1s", "start_wait": "5s", "check_keys": []string{l.CheckKey},
		"bundle": l.Storage.place(n.Storage.URL, l.Storage.keyFile),
	}.with(others))
	return n
}

func (l *Lab) NewStandalone(name string, others Settings) *Node {
	l.t.Helper()
	n := l.newNode(name)
	n.configure(Settings{"standalone": true}.with(others))
	return n
}

func (l *Lab) newNode(name string) *Node {
	n := &Node{Program: l.newProgram(name, node, "--config", l.path(name+".yml"))}
	n.listenAt(l.address())
	n.schedule = each(everySecond, PullBundle, SendRecords)
	l.Tool("", "admin-secret", "--out", l.path(name+"-admin"))
	n.Admin = l.readLine(name + "-admin")
	return n
}

func (n *Node) configure(others Settings) {
	n.settings = n.common().with(Settings{
		"data_folder":       n.DataFolder(),
		"admin_secret_file": n.lab.path(n.Name + "-admin"),
		"records":           n.lab.Receiver.Gate.URL + "/" + n.Name, "records_token_file": n.lab.Receiver.tokenFile,
	})
	n.Configure(others)
}

func (n *Node) Ask(pass string, question Question) Answer {
	n.lab.t.Helper()
	return n.lab.Do(n.URL, Call{Method: http.MethodPost, Path: "/v1/decisions", Credential: pass, Body: question})
}

func (n *Node) Must(state string, call Call) Answer {
	n.lab.t.Helper()
	answer := n.lab.Do(n.URL, call)
	if answer.State != "p2pd-"+state {
		n.lab.t.Fatalf("%s %s gives %d %s, wanted %s", call.Method, call.Path, answer.Status, answer.Body, state)
	}
	return answer
}

func (n *Node) SecondStart(others Settings) Ended {
	n.lab.t.Helper()
	path := n.lab.writeSettings(n.Name+"-second.yml", n.settings.with(others))
	return n.lab.run(n.environment, "", node, "--config", path)
}

func (n *Node) WaitBundle(newest string) {
	n.lab.t.Helper()
	wanted, _ := bundle.ParseNumber(newest)
	var health Health
	if !Until(followLimit, func() bool {
		health, _ = n.Health()
		has, _ := bundle.ParseNumber(health.Bundle)
		return has.Compare(wanted) >= 0
	}) {
		n.lab.t.Fatalf("%s has the bundle %s, wanted %s. Its problems: %q", n.Name, health.Bundle, newest, health.Problems)
	}
}

func (n *Node) WaitSaved() {
	n.lab.t.Helper()
	root := filepath.Join(n.DataFolder(), "bundle", "root")
	if !Until(followLimit, func() bool { _, err := os.Stat(root); return err == nil }) {
		n.lab.t.Fatalf("%s does not save its bundle", n.Name)
	}
}
