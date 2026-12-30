// Command agt-server runs the Stembot agent HTTP server: the /control and
// /mpi endpoints plus scheduled background maintenance tasks, mirroring
// stembot-rust's src/bin/server.rs.
package main

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/phnomcobra/stembot-go/internal/collections"
	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/messaging"
	"github.com/phnomcobra/stembot-go/internal/processor"
	"github.com/phnomcobra/stembot-go/internal/ticketing"
)

func every(d time.Duration, f func()) {
	if d <= 0 {
		slog.Warn("skipping scheduled task: non-positive interval", "interval", d)
		return
	}
	go func() {
		ticker := time.NewTicker(d)
		defer ticker.Stop()
		for range ticker.C {
			f()
		}
	}()
}

func main() {
	cfg := config.Get()
	config.Log(cfg)

	every(time.Duration(cfg.TicketTimeoutSecs)*time.Second, func() {
		if err := ticketing.ExpireTickets(); err != nil {
			slog.Error("error expiring tickets", "error", err)
		}
	})
	every(time.Duration(cfg.MessageTimeoutSecs)*time.Second, func() {
		if err := messaging.ExpireNetworkMessages(); err != nil {
			slog.Error("error expiring network messages", "error", err)
		}
	})
	every(60*time.Second, func() {
		if err := collections.VacuumAll(); err != nil {
			slog.Error("error vacuuming collections", "error", err)
		}
	})
	every(1*time.Second, processor.Replay)
	every(1*time.Second, processor.Polling)
	every(10*time.Second, processor.Advertizing)
	every(60*time.Second, processor.RotateAndExchangeKeys)

	mux := http.NewServeMux()
	mux.HandleFunc("/control", processor.ControlHandler)
	mux.HandleFunc("/mpi", processor.MpiHandler)

	addr := cfg.SocketHost + ":" + strconv.Itoa(int(cfg.SocketPort))
	slog.Info("starting server", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("server error", "error", err)
	}
}
