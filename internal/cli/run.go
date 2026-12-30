package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

// CmdRun executes command on agtuuid and prints its stdout/stderr, exiting
// with the remote process's status code.
func CmdRun(client *executor.AgentClient, agtuuid, command string, timeoutSecs uint64) error {
	form := models.NewSyncProcess()
	form.Command = models.NewCommandArgSingle(command)
	form.Timeout = int64(timeoutSecs)

	ticket := models.NewControlFormTicket(form)
	ticket.Dst = agtuuid
	resp, err := client.SendTicket(ticket)
	if err != nil {
		return err
	}
	result := PollTicket(client, resp, timeoutSecs*2)

	if result.Error != nil {
		fmt.Fprintln(os.Stderr, *result.Error)
		os.Exit(1)
	}
	sp, ok := result.Form.(models.SyncProcess)
	if !ok {
		return fmt.Errorf("unexpected response form %T", result.Form)
	}
	if sp.Error != nil {
		fmt.Fprintln(os.Stderr, *sp.Error)
		os.Exit(1)
	}
	if sp.Stdout != nil {
		fmt.Print(strings.TrimRight(*sp.Stdout, "\n") + "\n")
	}
	if sp.Stderr != nil {
		fmt.Fprint(os.Stderr, strings.TrimRight(*sp.Stderr, "\n")+"\n")
	}
	if sp.Status != nil && *sp.Status != 0 {
		os.Exit(int(*sp.Status))
	}
	return nil
}
