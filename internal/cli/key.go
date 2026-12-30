package cli

import (
	"fmt"
	"time"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

// CmdSetUserKey derives and installs a passphrase-based user key named
// objuuid on dstAgtuuid, optionally scoped to agtuuid.
func CmdSetUserKey(client *executor.AgentClient, dstAgtuuid, objuuid, passphrase, agtuuid string, delay *uint64, timeoutSecs uint64) error {
	fmt.Printf("Setting user key '%s' on agent: %s\n", objuuid, dstAgtuuid)
	if delay != nil {
		fmt.Printf("Waiting %d seconds before creating user key...\n", *delay)
		time.Sleep(time.Duration(*delay) * time.Second)
	}

	form := models.CreateUserKey{Objuuid: objuuid, Passphrase: &passphrase}
	if agtuuid != "" {
		form.Agtuuid = &agtuuid
	}
	ticket := models.NewControlFormTicket(form)
	ticket.Dst = dstAgtuuid
	resp, err := client.SendTicket(ticket)
	if err != nil {
		return err
	}
	result := PollTicket(client, resp, timeoutSecs)

	if result.ServiceTime == nil {
		return fmt.Errorf("user key ticket was not serviced")
	}
	if result.Error != nil {
		return fmt.Errorf("%s", *result.Error)
	}
	if f, ok := result.Form.(models.CreateUserKey); ok && f.Error != nil {
		return fmt.Errorf("%s", *f.Error)
	}

	fmt.Printf("User key '%s' set on agent %s\n", objuuid, dstAgtuuid)
	return nil
}
