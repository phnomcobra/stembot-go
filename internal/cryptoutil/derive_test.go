package cryptoutil

import (
	"encoding/hex"
	"testing"
)

// TestDeriveUserKeyMatchesRustFixture cross-checks against the Rust unit
// test fixture `user_key_derivation_matches_python_fixture` in crypto.rs.
func TestDeriveUserKeyMatchesRustFixture(t *testing.T) {
	got := DeriveUserKey("correct horse battery staple", "shared-user-key")
	want := "035347be3c41eaece303cf4ab8ac565cfb20afd5ac8ee44f7010a1a27d5df8d0"
	if hex.EncodeToString(got[:]) != want {
		t.Fatalf("derive user key mismatch:\n got %s\nwant %s", hex.EncodeToString(got[:]), want)
	}
}
