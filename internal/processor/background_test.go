package processor

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/peering"
)

// TestPollingSkipsOverlappingRequestsToSamePeer guards against a regression
// where Polling (ticking every second) spawned a brand new outbound request
// to every polling-enabled peer on every tick, regardless of whether an
// earlier request to that same peer was still outstanding. Against a slow
// or struggling peer, that pile-up of ever more concurrent requests both
// exhausts the poller's own resources and further overloads the struggling
// peer, a feedback loop that can crash it. Polling must skip a peer that
// already has a request in flight, and resume polling it once that request
// completes.
func TestPollingSkipsOverlappingRequestsToSamePeer(t *testing.T) {
	setupIsolatedAgent(t)

	var calls int32
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		started <- struct{}{}
		if n == 1 {
			<-release
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	agtuuid := config.Get().Agtuuid
	peerID := agtuuid + "-peer"
	url := srv.URL
	if err := peering.CreatePeer(peerID, &url, nil, true); err != nil {
		t.Fatalf("CreatePeer: %v", err)
	}

	// First tick: spawns a request that blocks in the handler above.
	Polling()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for first poll to reach the server")
	}

	// A second tick while the first request is still outstanding must not
	// issue another request to the same peer.
	Polling()
	select {
	case <-started:
		t.Fatalf("Polling issued an overlapping request while one was already in flight")
	case <-time.After(150 * time.Millisecond):
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected 1 call while first poll is in flight, got %d", got)
	}

	// Unblock the first request and wait for the in-flight marker to clear.
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, inFlight := pollInFlight.Load(url); !inFlight {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for poll to leave the in-flight set")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Polling should resume against the peer once it is no longer in flight.
	Polling()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected polling to resume once the prior request completed")
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("expected 2 total calls after polling resumed, got %d", got)
	}
}
