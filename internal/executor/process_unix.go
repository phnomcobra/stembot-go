//go:build !windows

package executor

import (
	"os/exec"
	"syscall"
)

// setProcessGroup puts cmd in its own process group so that, if it is a
// shell wrapping a real command (e.g. "sh -c ..."), killProcessGroup can
// terminate the shell's children along with it.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessGroup sends SIGKILL to every process in cmd's process group.
// A negative pid targets the whole group rather than just cmd.Process.
func killProcessGroup(cmd *exec.Cmd) error {
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
