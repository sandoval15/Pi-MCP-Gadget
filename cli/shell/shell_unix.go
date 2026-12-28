//go:build !windows

package shell

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func build(command string) *exec.Cmd {
	cmd := exec.Command("sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// tree es el grupo de procesos del comando.
type tree struct{ pid int }

func start(cmd *exec.Cmd) (*tree, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &tree{cmd.Process.Pid}, nil
}

func (t *tree) kill()  { syscall.Kill(-t.pid, syscall.SIGKILL) }
func (t *tree) close() {}

func Name() string   { return "sh" }
func System() string { return runtime.GOOS }
func Arch() string   { return runtime.GOARCH }
func Admin() bool    { return os.Geteuid() == 0 }
