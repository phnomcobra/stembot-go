// Package config loads and caches the agent's runtime Config singleton from
// the kvstore collection, mirroring Rust's config.rs + models/config.rs.
package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"

	"github.com/google/uuid"

	"github.com/phnomcobra/stembot-go/internal/collections"
	"github.com/phnomcobra/stembot-go/internal/models"
)

var (
	once   sync.Once
	cached models.Config
)

// Get returns the process-wide Config singleton, loading it from the
// kvstore on first use.
func Get() models.Config {
	once.Do(func() {
		cached = Load()
	})
	return cached
}

func kvStr(store kvGetter, key, def string) string {
	defJSON, _ := json.Marshal(def)
	raw, err := store.Get(key, defJSON)
	if err != nil || raw == nil || string(raw) == "null" {
		return def
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return def
	}
	return s
}

func kvU32(store kvGetter, key string, def uint32) uint32 {
	defJSON, _ := json.Marshal(def)
	raw, err := store.Get(key, defJSON)
	if err != nil || raw == nil || string(raw) == "null" {
		return def
	}
	var n uint32
	if err := json.Unmarshal(raw, &n); err != nil {
		return def
	}
	return n
}

type kvGetter interface {
	Get(name string, defaultVal json.RawMessage) (json.RawMessage, error)
}

// Load reads every config value from the kvstore, seeding defaults for any
// missing keys, bypassing the cached singleton. Most callers should use Get.
func Load() models.Config {
	store, err := collections.OpenKVStore()
	if err != nil {
		slog.Error("failed to open kvstore; using built-in defaults", "error", err)
		return defaultConfig()
	}

	agtuuidDefault := uuid.NewString()
	agtuuid := kvStr(store, "agtuuid", agtuuidDefault)

	socketPort := kvU32(store, "socket_port", 8080)

	logLevelApp, err := models.ParseLogLevel(kvStr(store, "log_level_app", "INFO"))
	if err != nil {
		logLevelApp = models.LogLevelInfo
	}
	logLevelAPI, err := models.ParseLogLevel(kvStr(store, "log_level_api", "INFO"))
	if err != nil {
		logLevelAPI = models.LogLevelInfo
	}

	return models.Config{
		Agtuuid:            agtuuid,
		Workers:            kvU32(store, "workers", 2),
		SocketHost:         kvStr(store, "socket_host", "0.0.0.0"),
		SocketPort:         uint16(socketPort),
		ClientControlURL:   kvStr(store, "client_control_url", "http://localhost:8080"),
		LogLevelApp:        logLevelApp,
		LogLevelAPI:        logLevelAPI,
		PeerTimeoutSecs:    kvU32(store, "peer_timeout_secs", 60),
		PeerRefreshSecs:    kvU32(store, "peer_refresh_secs", 30),
		MaxWeight:          kvU32(store, "max_weight", 60),
		TicketTimeoutSecs:  kvU32(store, "ticket_timeout_secs", 60),
		MessageTimeoutSecs: kvU32(store, "message_timeout_secs", 60),
	}
}

func defaultConfig() models.Config {
	return models.Config{
		Agtuuid:            uuid.NewString(),
		Workers:            2,
		SocketHost:         "0.0.0.0",
		SocketPort:         8080,
		ClientControlURL:   "http://localhost:8080",
		LogLevelApp:        models.LogLevelInfo,
		LogLevelAPI:        models.LogLevelInfo,
		PeerTimeoutSecs:    60,
		PeerRefreshSecs:    30,
		MaxWeight:          60,
		TicketTimeoutSecs:  60,
		MessageTimeoutSecs: 60,
	}
}

// Log logs the configuration via slog.
func Log(c models.Config) {
	slog.Info(fmt.Sprintf(
		"\n  agtuuid:              %s\n  workers:              %d\n  socket_host:          %s\n  socket_port:          %d\n  client_control_url:   %s\n  log_level_app:        %s\n  log_level_api:        %s\n  peer_timeout_secs:    %d\n  peer_refresh_secs:    %d\n  max_weight:           %d\n  ticket_timeout_secs:  %d\n  message_timeout_secs: %d",
		c.Agtuuid, c.Workers, c.SocketHost, c.SocketPort, c.ClientControlURL,
		c.LogLevelApp, c.LogLevelAPI, c.PeerTimeoutSecs, c.PeerRefreshSecs,
		c.MaxWeight, c.TicketTimeoutSecs, c.MessageTimeoutSecs,
	))
}
