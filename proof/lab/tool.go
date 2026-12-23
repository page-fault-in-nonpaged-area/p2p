package lab

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
)

type Ended struct {
	Out, Err string
	Code     int
}

func (l *Lab) run(environment []string, input, program string, arguments ...string) Ended {
	l.t.Helper()
	command := exec.Command(filepath.Join(programs, program), arguments...)
	command.Env, command.Dir, command.Stdin = environment, l.Folder, strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	if _, ended := errors.AsType[*exec.ExitError](err); err != nil && !ended {
		l.t.Fatal(err)
	}
	return Ended{Out: stdout.String(), Err: stderr.String(), Code: command.ProcessState.ExitCode()}
}

func (l *Lab) Tool(input string, arguments ...string) string {
	l.t.Helper()
	ended := l.TryTool(input, arguments...)
	if ended.Code != 0 {
		l.t.Fatalf("p2p %v ends with the code %d: %s", arguments, ended.Code, ended.Err)
	}
	return ended.Out
}

func (l *Lab) TryTool(input string, arguments ...string) Ended {
	l.t.Helper()
	return l.run([]string{}, input, tool, arguments...)
}
