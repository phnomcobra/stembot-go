package processor

import (
	"log/slog"

	"github.com/phnomcobra/stembot-go/internal/collections"
	"github.com/phnomcobra/stembot-go/internal/cryptoutil"
	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/messaging"
	"github.com/phnomcobra/stembot-go/internal/models"
	"github.com/phnomcobra/stembot-go/internal/peering"
)

// Replay replays pending network messages stored without a specific destination.
func Replay() {
	messages, err := messaging.PopNetworkMessages([]dao.Query{{Attribute: "dest", Expression: "$eq:null"}})
	if err != nil {
		slog.Error("replay error", "error", err)
		return
	}
	for _, message := range messages {
		go RouteNetworkMessage(message)
	}
}

// Polling polls all peers with polling enabled for pending messages.
func Polling() {
	peersCol, err := collections.OpenPeers()
	if err != nil {
		slog.Error("polling: failed to open peers", "error", err)
		return
	}
	peerObjs, err := peersCol.Find([]dao.Query{
		{Attribute: "polling", Expression: "true"},
		{Attribute: "url", Expression: "$!eq:null"},
	})
	if err != nil {
		slog.Error("polling: failed to get peers", "error", err)
		return
	}
	for _, obj := range peerObjs {
		peer := obj.Value
		go func() {
			if peer.URL == nil {
				return
			}
			client := executor.NewAgentClient(*peer.URL)
			resp, err := client.SendNetworkMessage(models.NetworkMessagesRequest{})
			if err != nil {
				slog.Error("poll error", "url", *peer.URL, "error", err)
				return
			}
			switch m := resp.(type) {
			case models.NetworkMessagesResponse:
				for _, msg := range m.Messages {
					go RouteNetworkMessage(msg)
				}
			case models.Acknowledgement:
				if m.Error != nil {
					slog.Error("poll acknowledgement error", "error", *m.Error)
				}
			}
		}()
	}
}

// Advertizing ages routes and advertises current routes to all known peers.
func Advertizing() {
	if err := peering.AgeRoutes(1); err != nil {
		slog.Error("age_routes error", "error", err)
	}

	peers, err := peering.GetPeers()
	if err != nil {
		slog.Error("advertizing: failed to get peers", "error", err)
		return
	}
	for _, peer := range peers {
		if peer.Agtuuid == nil {
			continue
		}
		agtuuid := *peer.Agtuuid
		go func() {
			adv, err := peering.CreateRouteAdvertisement()
			if err != nil {
				slog.Error("create_route_advertisement error", "error", err)
				return
			}
			adv.Dest = &agtuuid
			RouteNetworkMessage(adv)
		}()
	}
}

// RotateAndExchangeKeys removes expired keys, rotates stale fallback keys,
// and exchanges active keys with each directly connected peer.
func RotateAndExchangeKeys() {
	km, err := cryptoutil.GlobalKeyManager()
	if err != nil {
		slog.Error("key manager initialization failed", "error", err)
		return
	}
	if err := km.DeleteExpiredKeys(); err != nil {
		slog.Error("delete expired keys failed", "error", err)
		return
	}
	deprecated, err := km.AllAutoKeysDeprecated()
	if err != nil {
		slog.Error("auto key age check failed", "error", err)
		return
	}
	if deprecated {
		if _, err := km.CreateAutoKey(); err != nil {
			slog.Error("auto key rotation failed", "error", err)
			return
		}
	}
	distributions, err := km.CreateKeyDistributions()
	if err != nil {
		slog.Error("creating key distributions failed", "error", err)
		return
	}
	peersCol, err := collections.OpenPeers()
	if err != nil {
		slog.Error("loading peers for key exchange failed", "error", err)
		return
	}
	peerObjs, err := peersCol.Find([]dao.Query{{Attribute: "url", Expression: "$!eq:null"}})
	if err != nil {
		slog.Error("loading peers for key exchange failed", "error", err)
		return
	}
	for _, obj := range peerObjs {
		peer := obj.Value
		if peer.URL == nil {
			continue
		}
		url := *peer.URL
		go func() {
			client := executor.NewAgentClient(url)
			resp, err := client.SendNetworkMessage(models.ExchangeKeys{Distributions: distributions})
			if err != nil {
				slog.Error("key exchange request failed", "url", url, "error", err)
				return
			}
			exchange, ok := resp.(models.ExchangeKeys)
			if !ok {
				return
			}
			agtuuid := ""
			if peer.Agtuuid != nil {
				agtuuid = *peer.Agtuuid
			}
			if err := km.ProcessKeyDistributions(exchange.Distributions, agtuuid); err != nil {
				slog.Error("processing received key distributions failed", "error", err)
			}
		}()
	}
}
