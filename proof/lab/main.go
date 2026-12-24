package lab

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	node    = "p2p-d"
	manager = "p2p-m"
	tool    = "p2p"
	gateway = "versitygw"
	module  = "github.com/page-fault-in-nonpaged-area/p2p-d"
)

var (
	Long     = flag.Bool("long", false, "also run the tests that need more than two minutes")
	programs string
)

func Main(m *testing.M) int {
	flag.Parse()
	folder, err := os.MkdirTemp("", "p2p-lab-")
	if err == nil {
		defer os.RemoveAll(folder)
		programs = folder
		err = build(folder)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

func build(folder string) error {
	if _, err := server(); err != nil {
		return err
	}
	path, err := exec.LookPath(gateway)
	if err != nil {
		return fmt.Errorf("the S3 server is missing: go install github.com/versity/versitygw/cmd/versitygw@v1.12.0")
	}
	if err := os.Symlink(path, filepath.Join(folder, gateway)); err != nil {
		return err
	}
	source, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", module).Output()
	if err != nil {
		return err
	}
	ofNode := strings.TrimSpace(string(source))
	ofManager := filepath.Join(filepath.Dir(ofNode), manager)
	for name, from := range map[string]string{node: ofNode, tool: ofNode, manager: ofManager} {
		command := exec.Command("go", "build", "-o", folder, "./cmd/"+name)
		command.Dir = from
		if out, err := command.CombinedOutput(); err != nil {
			return fmt.Errorf("build %s: %w\n%s", name, err, out)
		}
	}
	return nil
}
