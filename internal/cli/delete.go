package cli

import (
	"fmt"
	"os"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

// CmdDelete deletes all agents (deleteAll) or a specific agent (agtuuid).
func CmdDelete(client *executor.AgentClient, deleteAll bool, agtuuid string) error {
	var form models.ControlForm
	switch {
	case deleteAll:
		fmt.Println("Deleting all agents...")
		form = models.DeletePeers{}
	case agtuuid != "":
		fmt.Printf("Deleting agent: %s\n", agtuuid)
		ids := []string{agtuuid}
		form = models.DeletePeers{Agtuuids: &ids}
	default:
		fmt.Fprintln(os.Stderr, "Error: Use --all or --agtuuid <UUID>")
		return nil
	}

	resp, err := client.SendControlForm(form)
	if err != nil {
		return err
	}
	if f, ok := resp.(models.DeletePeers); ok && f.Error != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", *f.Error)
	}
	return nil
}
