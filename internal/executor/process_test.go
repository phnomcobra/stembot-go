package executor

import (
	"testing"

	"github.com/phnomcobra/stembot-go/internal/models"
)

func TestSyncProcessSingleCommand(t *testing.T) {
	form := models.NewSyncProcess()
	form.Command = models.NewCommandArgSingle("echo hello")
	result := SyncProcess(form)
	if result.Error != nil {
		t.Fatalf("unexpected error: %s", *result.Error)
	}
	if result.Stdout == nil || *result.Stdout != "hello\n" {
		t.Fatalf("expected stdout 'hello\\n', got %v", result.Stdout)
	}
	if result.Status == nil || *result.Status != 0 {
		t.Fatalf("expected status 0, got %v", result.Status)
	}
}

func TestSyncProcessMultiCommand(t *testing.T) {
	form := models.NewSyncProcess()
	form.Command = models.NewCommandArgMulti([]string{"echo", "multi"})
	result := SyncProcess(form)
	if result.Stdout == nil || *result.Stdout != "multi\n" {
		t.Fatalf("expected stdout 'multi\\n', got %v", result.Stdout)
	}
}

func TestSyncProcessTimeoutKillsProcess(t *testing.T) {
	form := models.NewSyncProcess()
	form.Timeout = 1
	form.Command = models.NewCommandArgSingle("sleep 5")
	result := SyncProcess(form)
	if result.Status != nil {
		t.Fatalf("expected no clean exit status for killed process, got %v", *result.Status)
	}
	if result.ElapsedTime == nil || *result.ElapsedTime >= 5.0 {
		t.Fatalf("expected process to be killed before 5s, elapsed=%v", derefElapsed(result.ElapsedTime))
	}
}

func derefElapsed(f *float64) any {
	if f == nil {
		return nil
	}
	return *f
}
