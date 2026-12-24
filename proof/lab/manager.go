package lab

import (
	"maps"
	"os"
)

const (
	CompareState = "/v1/state/compare"
	CleanStorage = "/v1/storage/clean"
	SendLog      = "/v1/log/send"
)

type Manager struct {
	*Program
	Master  string
	Storage *Gate
}

func (l *Lab) NewManager(name string, others Settings) *Manager {
	l.t.Helper()
	m := &Manager{Program: l.newProgram(name, manager, "serve", "--config", l.path(name+".yml")), Storage: l.Storage.newGate(name)}
	m.listenAt(l.address())
	m.schedule = each(everySecond, CompareState, SendLog)
	maps.Copy(m.schedule, each(everyMinute, CleanStorage))
	m.settings = m.common().with(Settings{
		"bundle":           l.Storage.place(m.Storage.URL, Bundles, l.Storage.keyFile),
		"own_part":         l.Storage.place(m.Storage.URL, OwnPart, l.Storage.keyFile),
		"signing_key_file": l.path("signing-key"), "check_keys": []string{l.CheckKey}, "compare_interval": "5s",
		"change_log": l.Receiver.Gate.URL + "/" + name, "change_log_token_file": l.Receiver.tokenFile,
	})
	m.Configure(others)
	return m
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
	m.lab.must(os.Remove(m.lab.path(m.Name + "-master")))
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
