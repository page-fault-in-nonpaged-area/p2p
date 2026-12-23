package lab

import (
	"path/filepath"
	"strings"
)

type Other func(p *Program, pair Pair) (arguments, environment []string)

func (l *Lab) NewProgram(name, path string, command Other) *Program {
	l.t.Helper()
	p := l.newProgram(name, "")
	p.listenAt(l.address())
	arguments, environment := command(p, l.Authority.issueToday(name, p.host()))
	p.command = append([]string{path}, arguments...)
	p.environment = append(p.environment, environment...)
	return p
}

func (p *Program) PublicAddress() string { return strings.TrimPrefix(p.URL, "https://") }

func (p *Program) RunInside(command ...string) { p.command = append(command, p.command...) }

func (s *Storage) NewGate(name string) *Gate { return s.newGate(name) }

func Built(name string) string { return filepath.Join(programs, name) }
