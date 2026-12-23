package faults

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	image       = "alpine:3.23"
	smallFolder = "/small"
	smallData   = smallFolder + "/data"
	smallSize   = "size=64m"
	holderLimit = "1800"
	diskIsFull  = "The node cannot save its bundle, because the disk is full."
)

type smallDisk struct {
	t    testing.TB
	name string
}

var dockerCommand = sync.OnceValue(func() []string {
	for _, command := range [][]string{{"docker"}, {"sudo", "-n", "docker"}} {
		if exec.Command(command[0], append(command[1:], "info")...).Run() == nil {
			return command
		}
	}
	return nil
})

func dockerWith(arguments ...string) *exec.Cmd {
	command := append(slices.Clone(dockerCommand()), arguments...)
	return exec.Command(command[0], command[1:]...)
}

func newSmallDisk(t testing.TB) *smallDisk {
	t.Helper()
	if dockerCommand() == nil {
		t.Skip("a full disk needs Docker, and neither docker nor sudo -n docker works here")
	}
	d := &smallDisk{t: t, name: fmt.Sprintf("p2p-faults-%08x", rand.Uint32())}
	docker(t, "volume", "create", "--driver", "local", "--opt", "type=tmpfs", "--opt", "device=tmpfs",
		"--opt", fmt.Sprintf("o=%s,uid=%d,gid=%d", smallSize, os.Getuid(), os.Getgid()), d.name)
	t.Cleanup(func() { docker(t, "volume", "rm", "--force", d.name) })
	docker(t, "run", "--detach", "--rm", "--name", d.holder(), "--user", me(), "--volume", d.name+":"+smallFolder, image, "sleep", holderLimit)
	t.Cleanup(func() { docker(t, "rm", "--force", d.holder(), d.name) })
	docker(t, "exec", d.holder(), "mkdir", "-p", smallData)
	return d
}

func me() string { return fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()) }

func (d *smallDisk) holder() string { return d.name + "-holder" }

func (d *smallDisk) fill() {
	d.t.Helper()
	dockerWith("exec", d.holder(), "dd", "if=/dev/zero", "of="+smallFolder+"/filler", "bs=4096").Run()
}

func (d *smallDisk) free() {
	d.t.Helper()
	docker(d.t, "exec", d.holder(), "rm", smallFolder+"/filler")
}

func docker(t testing.TB, arguments ...string) {
	t.Helper()
	if out, err := dockerWith(arguments...).CombinedOutput(); err != nil {
		t.Errorf("docker %s: %v\n%s", arguments[0], err, out)
	}
}

func (d *smallDisk) holds(s *stage, program string, environment ...string) {
	folders := []string{s.lab.Folder, filepath.Dir(program)}
	command := append(slices.Clone(dockerCommand()), "run", "--rm", "--name", d.name, "--network", "host", "--user", me(), "--volume", d.name+":"+smallFolder)
	for _, folder := range folders {
		command = append(command, "--volume", folder+":"+folder)
	}
	for _, variable := range append(environment, "SSL_CERT_FILE="+s.lab.Authority.File, fmt.Sprint("GOMAXPROCS=", s.lab.Processors)) {
		command = append(command, "--env", variable)
	}
	s.system.program().RunInside(append(command, image)...)
}

func fullDisk(s *stage) {
	s.publish(change{})
	s.launch()
	s.follow(time.Now())
	s.sees(healthy)
	s.rest(1)
	s.follows = nil
	saved := s.newest
	end := s.steady()
	s.disk.fill()
	took := s.follow(s.publishAfterALook(everything))
	s.sees(degraded, diskIsFull)
	time.Sleep(s.phase / 2)
	end()
	s.cut(dropped)
	s.stop()
	s.mayGoBackTo(versions{})
	s.launch()
	if after := s.probes.now(); after.ofPolicyAndData() != saved.shown() {
		s.t.Errorf("after a restart with a full disk, the answers come from %+v, wanted %+v", after, saved)
	}
	s.connect()
	s.follow(time.Now())
	s.disk.free()
	s.publish(everything)
	s.sees(healthy)
	s.follow(time.Now())
	s.follows = []time.Duration{took}
	s.steady()
	time.Sleep(s.phase / 2)
}

func smallNodeStage(t testing.TB, f form) *stage {
	t.Helper()
	disk := newSmallDisk(t)
	f.settings = lab.Settings{"data_folder": smallData}
	s := nodeStage(t, f)
	s.disk = disk
	disk.holds(s, lab.Built("p2p-d"))
	return s
}

func smallOPAStage(t testing.TB, f form) *stage {
	t.Helper()
	disk := newSmallDisk(t)
	s := newStage(t, f, func(l *lab.Lab, h *history) system { return newOPASystem(t, l, h, f.people, f.poll, smallData) })
	s.disk = disk
	disk.holds(s, *opaPath, s.system.(*opaSystem).environment()...)
	return s
}

func TestFault06FullDisk(t *testing.T) {
	t.Parallel()
	s := smallNodeStage(t, alone())
	fullDisk(s)
	s.finish()
	s.mustBeRight()
	s.stop()
}
