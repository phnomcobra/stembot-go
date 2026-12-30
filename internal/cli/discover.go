package cli

import (
	"fmt"
	"time"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

// CmdDiscover sends a DiscoverPeer control form to peerURL.
func CmdDiscover(client *executor.AgentClient, peerURL string, polling bool, delay *uint64, ttl *float64) error {
	if delay != nil {
		fmt.Printf("Waiting %d seconds before discovery...\n", *delay)
		time.Sleep(time.Duration(*delay) * time.Second)
	}

	fmt.Printf("Discovering peer: %s\n", peerURL)
	resp, err := client.SendControlForm(models.DiscoverPeer{URL: peerURL, Polling: polling, Ttl: ttl})
	if err != nil {
		return err
	}
	f, ok := resp.(models.DiscoverPeer)
	if !ok {
		return fmt.Errorf("unexpected response type %T", resp)
	}

	fmt.Println(Border70())
	if f.Error != nil {
		fmt.Printf("X Error: %s\n", *f.Error)
	} else {
		fmt.Println("Discovery Successful")
		if f.Agtuuid != nil {
			fmt.Printf("  Agent UUID:    %s\n", *f.Agtuuid)
		}
		fmt.Printf("  Peer URL:      %s\n", peerURL)
		if f.Ttl != nil {
			fmt.Printf("  TTL:           %.0fs\n", *f.Ttl)
		}
		fmt.Printf("  Polling Mode:  %v\n", f.Polling)
	}
	fmt.Println(Border70())
	return nil
}
