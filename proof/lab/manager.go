package lab

import (
	"maps"
	"net/http"
	"os"
)

const (
	ReleaseBundle = "/v1/bundle/release"
	CleanStorage  = "/v1/storage/clean"
	SendLog       = "/v1/log/send"

	OtherBundle = "The storage has a bundle that this p2p-m did not make. If this p2p-m is a copy, stop it. If its state must count, first stop every other p2p-m, and then delete the object root in the storage. It goes on after one (1) minute."
)

type Manager struct {
	*Program
	Master   string
	Storage  *Gate
	Database *DatabaseGate
	State    *Database
}

func (l *Lab) NewManager(name string, others Settings) *Manager {
	l.t.Helper()
	return l.NewManagerOn(l.newDatabase(""), name, others)
}

func (l *Lab) NewManagerOn(state *Database, name string, others Settings) *Manager {
	l.t.Helper()
	m := &Manager{State: state, Database: state.newGate(name), Storage: l.Storage.newGate(name)}
	m.Program = l.newProgram(name, manager, "serve", "--config", l.path(name+".yml"))
	m.listenAt(l.address())
	m.schedule = each(everySecond, ReleaseBundle, SendLog)
	maps.Copy(m.schedule, each(everyMinute, CleanStorage))
	m.settings = m.common().with(Settings{
		"database": m.Database.Address, "database_password_file": state.PasswordFile,
		"bundle":           l.Storage.place(m.Storage.URL, l.Storage.keyFile),
		"signing_key_file": l.path("signing-key"), "check_keys": []string{l.CheckKey},
		"change_log": l.Receiver.Gate.URL + "/" + name, "change_log_token_file": l.Receiver.tokenFile,
	})
	m.Configure(others)
	return m
}

func (m *Manager) Another(name string, others Settings) *Manager {
	m.lab.t.Helper()
	another := m.lab.NewManagerOn(m.State, name, others)
	another.Master = m.Master
	return another
}

func (m *Manager) Command(input string, arguments ...string) Ended {
	m.lab.t.Helper()
	arguments = append([]string{arguments[0], "--config", m.lab.path(m.Name + ".yml")}, arguments[1:]...)
	return m.lab.run(m.environment, input, manager, arguments...)
}

func (m *Manager) Init() {
	m.lab.t.Helper()
	m.newMaster("init")
}

func (m *Manager) ReplaceMaster() {
	m.lab.t.Helper()
	if err := os.Remove(m.lab.path(m.Name + "-master")); err != nil && !os.IsNotExist(err) {
		m.lab.t.Fatal(err)
	}
	m.newMaster("master-key")
}

func (m *Manager) newMaster(command string) {
	m.lab.t.Helper()
	name := m.Name + "-master"
	if ended := m.Command("yes\n", command, "--out", m.lab.path(name)); ended.Code != 0 {
		m.lab.t.Fatalf("%s ends with the code %d: %s", command, ended.Code, ended.Err)
	}
	m.Master = m.lab.readLine(name)
}

func (l *Lab) StartManager(others Settings) *Manager {
	l.t.Helper()
	m := l.NewManager("manage", others)
	m.Init()
	m.Start()
	m.WaitHealth("healthy")
	return m
}

func (l *Lab) StartNode(name string, others Settings) *Node {
	l.t.Helper()
	n := l.NewNode(name, others)
	n.Start()
	n.WaitHealth("healthy")
	return n
}

func (m *Manager) Newest() string {
	m.lab.t.Helper()
	var health Health
	var err error
	Until(startLimit, func() bool {
		health, err = m.Health()
		return err == nil
	})
	m.lab.must(err)
	return health.Bundle
}

func (m *Manager) Release() string {
	m.lab.t.Helper()
	return m.Must("000y-200-01", Call{Method: http.MethodPost, Path: ReleaseBundle}).Text("bundle")
}

func (m *Manager) CleanNow() {
	m.lab.t.Helper()
	m.State.ByHand("UPDATE bundle_release SET cleaned_at = cleaned_at - interval '11 minutes'")
	if answer := m.CallLocal(CleanStorage); answer.State != "p2pm-000r-200-01" {
		m.lab.t.Errorf("the cleaning of the storage gives %d %s", answer.Status, answer.Body)
	}
}
