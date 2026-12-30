package cryptoutil

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex: %v", err)
	}
	return b
}

// TestEAXMatchesPyCryptodomeVector cross-checks this EAX implementation
// against a known-answer vector generated with PyCryptodome's AES.MODE_EAX,
// which is what stembot-python uses on the wire. stembot-rust's `eax` crate
// implements the same standard EAX construction.
func TestEAXMatchesPyCryptodomeVector(t *testing.T) {
	keyBytes := mustHex(t, "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	nonce := mustHex(t, "000102030405060708090a0b0c0d0e0f")
	pt := mustHex(t, "68656c6c6f207374656d626f7420776f726c642c207468697320697320612074657374206f6620414553"+"2d3235362d4541582063726f737320636f6d70617421")
	wantCT := mustHex(t, "1cf7ff70a671764e251f004ff653462e2bbc8764e42c8acb20123254a314ea6d6d5b65e36b505b58e0ce892842c6817cc3befdab77119e5924560109cc7e3246")
	wantTag := mustHex(t, "f56fad0efcd89b58cce0da42dbb911a8")

	var key [32]byte
	copy(key[:], keyBytes)

	tag, ct, err := encryptWithNonce(key, nonce, pt)
	if err != nil {
		t.Fatalf("encryptWithNonce: %v", err)
	}
	if !bytes.Equal(ct, wantCT) {
		t.Fatalf("ciphertext mismatch:\n got %x\nwant %x", ct, wantCT)
	}
	if !bytes.Equal(tag, wantTag) {
		t.Fatalf("tag mismatch:\n got %x\nwant %x", tag, wantTag)
	}

	plain, err := Decrypt(key, nonce, tag, ct)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(plain, pt) {
		t.Fatalf("plaintext mismatch after decrypt:\n got %x\nwant %x", plain, pt)
	}
}

func TestEAXRoundTripRandomNonce(t *testing.T) {
	var key [32]byte
	for i := range key {
		key[i] = byte(i * 7)
	}
	plaintext := []byte("round trip plaintext message of arbitrary length")

	nonce, tag, ct, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := Decrypt(key, nonce[:], tag, ct)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("round trip mismatch: got %q want %q", got, plaintext)
	}
}

func TestEAXDecryptRejectsTamperedCiphertext(t *testing.T) {
	var key [32]byte
	plaintext := []byte("tamper test")
	nonce, tag, ct, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	ct[0] ^= 0xFF
	if _, err := Decrypt(key, nonce[:], tag, ct); err == nil {
		t.Fatalf("expected MAC verification failure for tampered ciphertext")
	}
}

func TestEAXEmptyPlaintext(t *testing.T) {
	var key [32]byte
	nonce, tag, ct, err := Encrypt(key, nil)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if len(ct) != 0 {
		t.Fatalf("expected empty ciphertext, got %d bytes", len(ct))
	}
	got, err := Decrypt(key, nonce[:], tag, ct)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty plaintext, got %d bytes", len(got))
	}
}
