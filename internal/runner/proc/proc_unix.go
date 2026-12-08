//go:build unix

package proc

import (
	"os/exec"
	"syscall"
)

// killTree makes cancellation reach the processes spawned by the command.
func killTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
