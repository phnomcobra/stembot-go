package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

// CmdStat retrieves and displays configuration, peers, routes, and key
// metadata from agtuuid.
func CmdStat(client *executor.AgentClient, agtuuid string, timeoutSecs uint64) error {
	start := time.Now()

	send := func(form models.ControlForm) models.ControlFormTicket {
		ticket := models.NewControlFormTicket(form)
		ticket.Dst = agtuuid
		ticket.Tracing = true
		resp, err := client.SendTicket(ticket)
		if err != nil {
			fmt.Printf("send ticket error: %v\n", err)
			return ticket
		}
		return PollTicket(client, resp, timeoutSecs)
	}

	var cfgTicket, peersTicket, routesTicket, keysTicket models.ControlFormTicket
	var wg sync.WaitGroup
	wg.Add(4)
	go func() { defer wg.Done(); cfgTicket = send(models.GetConfig{}) }()
	go func() { defer wg.Done(); peersTicket = send(models.GetPeers{}) }()
	go func() { defer wg.Done(); routesTicket = send(models.GetRoutes{}) }()
	go func() { defer wg.Done(); keysTicket = send(models.GetKeyMetadata{}) }()
	wg.Wait()

	fmt.Println(Border70())
	fmt.Printf("Elapsed Time: %.3fs\n", time.Since(start).Seconds())
	fmt.Println(Border70())

	if cfg, ok := cfgTicket.Form.(models.GetConfig); ok && cfg.Config != nil {
		fmt.Println("Configuration:")
		var decoded map[string]any
		if err := json.Unmarshal(cfg.Config, &decoded); err == nil {
			keys := make([]string, 0, len(decoded))
			for k := range decoded {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Printf("  %-22s %v\n", k+":", decoded[k])
			}
		}
	}

	if gp, ok := peersTicket.Form.(models.GetPeers); ok {
		fmt.Println("Network Peers:")
		for _, p := range gp.Peers {
			agt := ""
			if p.Agtuuid != nil {
				agt = *p.Agtuuid
			}
			url := ""
			if p.URL != nil {
				url = *p.URL
			}
			fmt.Printf("  %s ... Polling: %v URL: %s\n", agt, p.Polling, url)
		}
	}

	if gr, ok := routesTicket.Form.(models.GetRoutes); ok {
		routes := gr.Routes
		sort.Slice(routes, func(i, j int) bool { return routes[i].Agtuuid < routes[j].Agtuuid })
		fmt.Println("Network Routes:")
		for _, r := range routes {
			fmt.Printf("  %s -> %s (weight: %d)\n", r.Agtuuid, r.Gtwuuid, r.Weight)
		}
	}

	if gk, ok := keysTicket.Form.(models.GetKeyMetadata); ok && gk.Metadata != nil {
		fmt.Println("Keys:")
		fmt.Printf("  %-6s %-38s %-38s %s\n", "Type", "Object UUID", "Agent UUID", "TTL")
		for _, k := range *gk.Metadata {
			agt := ""
			if k.Agtuuid != nil {
				agt = *k.Agtuuid
			}
			fmt.Printf("  %-6s %-38s %-38s %s\n", k.Type, k.Objuuid, agt, formatTTL(k.Ttl))
		}
	}

	hops := cfgTicket.Hops
	sort.Slice(hops, func(i, j int) bool { return hops[i].HopTime < hops[j].HopTime })
	if len(hops) > 0 {
		fmt.Println("Network Hops:")
		for i, h := range hops {
			fmt.Printf("  [%d] %s %s @ %s\n", i, h.Agtuuid, h.Type, time.Unix(int64(h.HopTime), 0).UTC().Format(time.RFC3339))
		}
	}

	fmt.Println(Border70())
	return nil
}

// formatTTL renders ttlSecs with the coarsest unit that keeps it readable:
// seconds below a minute, minutes below an hour, hours below a day, and
// days otherwise.
func formatTTL(ttlSecs float64) string {
	switch {
	case ttlSecs < 60:
		return fmt.Sprintf("%.0fs", ttlSecs)
	case ttlSecs < 3600:
		return fmt.Sprintf("%.1fm", ttlSecs/60)
	case ttlSecs < 86400:
		return fmt.Sprintf("%.1fh", ttlSecs/3600)
	default:
		return fmt.Sprintf("%.1fd", ttlSecs/86400)
	}
}
