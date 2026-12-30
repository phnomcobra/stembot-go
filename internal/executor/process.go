package executor

import (
	"bytes"
	"os/exec"
	"runtime"
	"time"

	"github.com/phnomcobra/stembot-go/internal/models"
)

// SyncProcess executes a subprocess with timeout enforcement and output
// capture, mirroring stembot-rust's executor::process::sync_process.
func SyncProcess(form models.SyncProcess) models.SyncProcess {
	var cmd *exec.Cmd
	if form.Command.IsMulti() {
		args := form.Command.Multi
		if len(args) == 0 {
			form.Error = ptrString("empty command list")
			return form
		}
		cmd = exec.Command(args[0], args[1:]...)
	} else {
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/C", form.Command.Single)
		} else {
			cmd = exec.Command("sh", "-c", form.Command.Single)
		}
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Run in its own process group so that, if cmd is a shell wrapping the
	// real command (e.g. "sh -c ..."), a timeout can kill the whole tree
	// instead of leaving an orphaned grandchild running past the deadline.
	setProcessGroup(cmd)

	start := time.Now()
	form.StartTime = floatPtr(float64(time.Now().UnixNano()) / 1e9)

	if err := cmd.Start(); err != nil {
		form.ElapsedTime = floatPtr(0.0)
		form.Error = ptrString(err.Error())
		return form
	}

	timeout := time.Duration(form.Timeout) * time.Second
	timer := time.AfterFunc(timeout, func() {
		_ = killProcessGroup(cmd)
	})

	err := cmd.Wait()
	timer.Stop()

	form.ElapsedTime = floatPtr(time.Since(start).Seconds())
	form.Stdout = ptrString(stdout.String())
	form.Stderr = ptrString(stderr.String())
	if exitErr, ok := err.(*exec.ExitError); ok {
		if code := exitErr.ExitCode(); code != -1 {
			c := int64(code)
			form.Status = &c
		}
		// code == -1 means the process was terminated by a signal (e.g. our
		// timeout kill); leave Status unset, matching Rust's
		// ExitStatus::code() returning None in that case.
	} else if err != nil {
		form.Error = ptrString(err.Error())
	} else {
		var code int64
		form.Status = &code
	}
	return form
}

func floatPtr(f float64) *float64 { return &f }
