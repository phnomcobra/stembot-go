//go:build windows

package executor

import (
	"os/exec"
	"strconv"
	"syscall"
)

// setProcessGroup starts cmd in a new process group. Combined with
// killProcessGroup's "taskkill /T", this ensures that if cmd is a shell
// wrapping a real command (e.g. "cmd /C ..."), the whole tree is terminated.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// killProcessGroup terminates cmd's entire process tree via taskkill, since
// Windows has no direct equivalent of POSIX's kill(-pgid). It falls back to
// killing just cmd.Process if taskkill itself fails to run.
func killProcessGroup(cmd *exec.Cmd) error {
	pid := strconv.Itoa(cmd.Process.Pid)
	if err := exec.Command("taskkill", "/T", "/F", "/PID", pid).Run(); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
