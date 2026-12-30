// Package peering implements peer and route management for network
// topology discovery and maintenance, mirroring Rust's peering.rs.
package peering

import (
	"time"

	"github.com/phnomcobra/stembot-go/internal/collections"
	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/models"
)

func unixNow() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// ── Peer management ─────────────────────────────────────────────────────────

// TouchPeer refreshes a peer's timestamps, or creates it if it doesn't exist.
func TouchPeer(agtuuid string) error {
	peersCol, err := collections.OpenPeers()
	if err != nil {
		return err
	}
	matches, err := peersCol.Find([]dao.Query{{Attribute: "agtuuid", Expression: agtuuid}})
	if err != nil {
		return err
	}
	cfg := config.Get()
	if len(matches) == 0 {
		return CreatePeer(agtuuid, nil, uint32Ptr(cfg.PeerTimeoutSecs), false)
	}
	peer := matches[0]
	if peer.Value.URL == nil && peer.Value.RefreshTime != nil && *peer.Value.RefreshTime < unixNow() {
		return CreatePeer(agtuuid, nil, uint32Ptr(cfg.PeerTimeoutSecs), false)
	}
	return nil
}

// DeletePeer removes agtuuid from the peer collection.
func DeletePeer(agtuuid string) error {
	peersCol, err := collections.OpenPeers()
	if err != nil {
		return err
	}
	_, err = peersCol.Pop([]dao.Query{{Attribute: "agtuuid", Expression: agtuuid}})
	return err
}

// DeletePeers removes all peers.
func DeletePeers() error {
	peersCol, err := collections.OpenPeers()
	if err != nil {
		return err
	}
	_, err = peersCol.Pop(nil)
	return err
}

// CreatePeer creates or updates a peer. ttl sets destroy_time/refresh_time
// relative to now and the configured peer_refresh_secs.
func CreatePeer(agtuuid string, url *string, ttl *uint32, polling bool) error {
	peersCol, err := collections.OpenPeers()
	if err != nil {
		return err
	}
	matches, err := peersCol.Find([]dao.Query{{Attribute: "agtuuid", Expression: agtuuid}})
	if err != nil {
		return err
	}

	var peer *dao.Object[models.Peer]
	if len(matches) == 1 {
		peer = matches[0]
	} else {
		peer, err = peersCol.GetObject("")
		if err != nil {
			return err
		}
	}

	id := agtuuid
	peer.Value.Agtuuid = &id
	peer.Value.URL = url
	peer.Value.Polling = polling

	if ttl != nil {
		now := unixNow()
		destroy := now + float64(*ttl)
		refresh := now + float64(config.Get().PeerRefreshSecs)
		peer.Value.DestroyTime = &destroy
		peer.Value.RefreshTime = &refresh
	} else {
		peer.Value.DestroyTime = nil
		peer.Value.RefreshTime = nil
	}

	return peer.Commit()
}

// ── Route management ────────────────────────────────────────────────────────

// DeleteRoute deletes the route(s) from agtuuid via gtwuuid.
func DeleteRoute(agtuuid, gtwuuid string) error {
	routesCol, err := collections.OpenRoutes()
	if err != nil {
		return err
	}
	matches, err := routesCol.Find([]dao.Query{
		{Attribute: "agtuuid", Expression: agtuuid},
		{Attribute: "gtwuuid", Expression: gtwuuid},
	})
	if err != nil {
		return err
	}
	for _, obj := range matches {
		if err := obj.Destroy(); err != nil {
			return err
		}
	}
	return nil
}

// AgeRoutes increases the weight of all routes by v, deleting any that
// exceed the configured max weight.
func AgeRoutes(v int64) error {
	routesCol, err := collections.OpenRoutes()
	if err != nil {
		return err
	}
	maxWeight := int64(config.Get().MaxWeight)
	all, err := routesCol.Find(nil)
	if err != nil {
		return err
	}
	for _, obj := range all {
		if obj.Value.Weight > maxWeight {
			if err := obj.Destroy(); err != nil {
				return err
			}
		} else {
			obj.Value.Weight += v
			if err := obj.Commit(); err != nil {
				return err
			}
		}
	}
	return nil
}

// CreateRoute creates or updates a route (agtuuid via gtwuuid) with weight.
func CreateRoute(agtuuid, gtwuuid string, weight int64) error {
	routesCol, err := collections.OpenRoutes()
	if err != nil {
		return err
	}
	matches, err := routesCol.Find([]dao.Query{
		{Attribute: "agtuuid", Expression: agtuuid},
		{Attribute: "gtwuuid", Expression: gtwuuid},
	})
	if err != nil {
		return err
	}
	switch len(matches) {
	case 0:
		_, err = routesCol.BuildObject(models.Route{Agtuuid: agtuuid, Gtwuuid: gtwuuid, Weight: weight})
		return err
	case 1:
		route := matches[0]
		if route.Value.Weight > weight {
			route.Value.Weight = weight
			return route.Commit()
		}
		return nil
	default:
		for _, route := range matches {
			if err := route.Destroy(); err != nil {
				return err
			}
		}
		_, err = routesCol.BuildObject(models.Route{Agtuuid: agtuuid, Gtwuuid: gtwuuid, Weight: weight})
		return err
	}
}

// ── Route advertisements ────────────────────────────────────────────────────

// ProcessRouteAdvertisement processes a route advertisement from a peer,
// creating local routes (ignoring routes to self or already-known peers),
// then prunes stale data.
func ProcessRouteAdvertisement(adv models.Advertisement) error {
	peersCol, err := collections.OpenPeers()
	if err != nil {
		return err
	}
	ignored := map[string]bool{config.Get().Agtuuid: true}
	all, err := peersCol.Find(nil)
	if err != nil {
		return err
	}
	for _, p := range all {
		if p.Value.Agtuuid != nil {
			ignored[*p.Value.Agtuuid] = true
		}
	}

	for _, route := range adv.Routes {
		if ignored[route.Agtuuid] {
			continue
		}
		if err := CreateRoute(route.Agtuuid, adv.Agtuuid, route.Weight+1); err != nil {
			return err
		}
	}
	return Prune()
}

// CreateRouteAdvertisement builds an advertisement containing all known
// routes (re-gatewayed through self) and directly reachable peers, after
// pruning stale data.
func CreateRouteAdvertisement() (models.Advertisement, error) {
	if err := Prune(); err != nil {
		return models.Advertisement{}, err
	}
	routesCol, err := collections.OpenRoutes()
	if err != nil {
		return models.Advertisement{}, err
	}
	peersCol, err := collections.OpenPeers()
	if err != nil {
		return models.Advertisement{}, err
	}

	agtuuid := config.Get().Agtuuid
	adv := models.Advertisement{Agtuuid: agtuuid, Routes: []models.Route{}}

	routeObjs, err := routesCol.Find(nil)
	if err != nil {
		return models.Advertisement{}, err
	}
	for _, obj := range routeObjs {
		route := obj.Value
		route.Gtwuuid = agtuuid
		adv.Routes = append(adv.Routes, route)
	}

	peerObjs, err := peersCol.Find([]dao.Query{{Attribute: "agtuuid", Expression: "$!eq:null"}})
	if err != nil {
		return models.Advertisement{}, err
	}
	for _, obj := range peerObjs {
		if obj.Value.Agtuuid != nil {
			adv.Routes = append(adv.Routes, models.Route{Agtuuid: *obj.Value.Agtuuid, Gtwuuid: agtuuid, Weight: 0})
		}
	}
	return adv, nil
}

// ── Peer/route queries ───────────────────────────────────────────────────────

// GetPeers returns all known peers.
func GetPeers() ([]models.Peer, error) {
	peersCol, err := collections.OpenPeers()
	if err != nil {
		return nil, err
	}
	all, err := peersCol.Find(nil)
	if err != nil {
		return nil, err
	}
	out := make([]models.Peer, 0, len(all))
	for _, p := range all {
		out = append(out, p.Value)
	}
	return out, nil
}

// GetRoutes returns all known routes.
func GetRoutes() ([]models.Route, error) {
	routesCol, err := collections.OpenRoutes()
	if err != nil {
		return nil, err
	}
	all, err := routesCol.Find(nil)
	if err != nil {
		return nil, err
	}
	out := make([]models.Route, 0, len(all))
	for _, r := range all {
		out = append(out, r.Value)
	}
	return out, nil
}

// Prune removes expired peers and routes with invalid or redundant gateways.
func Prune() error {
	peersCol, err := collections.OpenPeers()
	if err != nil {
		return err
	}
	routesCol, err := collections.OpenRoutes()
	if err != nil {
		return err
	}

	now := unixNow()
	knownPeers := map[string]bool{}
	peerObjs, err := peersCol.Find(nil)
	if err != nil {
		return err
	}
	for _, p := range peerObjs {
		if p.Value.DestroyTime != nil && *p.Value.DestroyTime < now {
			if err := p.Destroy(); err != nil {
				return err
			}
			continue
		}
		if p.Value.Agtuuid != nil {
			knownPeers[*p.Value.Agtuuid] = true
		}
	}

	agtuuid := config.Get().Agtuuid
	routeObjs, err := routesCol.Find(nil)
	if err != nil {
		return err
	}
	for _, r := range routeObjs {
		switch {
		case !knownPeers[r.Value.Gtwuuid]:
			if err := r.Destroy(); err != nil {
				return err
			}
		case knownPeers[r.Value.Agtuuid]:
			if err := r.Destroy(); err != nil {
				return err
			}
		case r.Value.Agtuuid == agtuuid:
			if err := r.Destroy(); err != nil {
				return err
			}
		}
	}
	return nil
}

func uint32Ptr(v uint32) *uint32 { return &v }
