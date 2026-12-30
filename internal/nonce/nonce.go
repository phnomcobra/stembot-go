// Package nonce implements an in-memory, thread-safe replay cache for AES
// nonces, mirroring Rust's nonce.rs / Python's stembot/nonce.py.
package nonce

import (
	"sync"
	"time"
)

// ExpirationSecs is the rolling window within which a replayed nonce is rejected.
const ExpirationSecs = 300.0

var (
	mu   sync.Mutex
	seen = map[string]float64{}
)

func unixNow() float64 {
	return float64(time.Now().UnixNano()) / 1e9
}

// Check reports whether nonce has not been used within the expiration
// window (and records it as seen), or false if it is a replay of a still
// valid nonce. Expired entries are swept lazily on every call.
func Check(n []byte) bool {
	return checkAt(n, unixNow())
}

func checkAt(n []byte, now float64) bool {
	mu.Lock()
	defer mu.Unlock()

	for k, createTime := range seen {
		if now-createTime > ExpirationSecs {
			delete(seen, k)
		}
	}

	key := string(n)
	if _, ok := seen[key]; ok {
		return false
	}
	seen[key] = now
	return true
}
