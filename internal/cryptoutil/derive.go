// Package cryptoutil also implements key derivation and the local key
// manager, mirroring stembot-rust's crypto.rs / stembot-python's crypto.py.
package cryptoutil

import (
	"crypto/sha256"
	"fmt"

	"golang.org/x/crypto/pbkdf2"
)

const kdfIterations = 200_000

// DeriveUserKey derives the 32-byte user key shared by peers using the same
// passphrase and key UUID.
//
// The versioned salt ("stembot:user-key:v1:{objuuid}") and PBKDF2-HMAC-SHA256
// parameters are part of the cross-implementation protocol and must remain
// compatible with stembot-rust and stembot-python.
func DeriveUserKey(passphrase, objuuid string) [32]byte {
	salt := fmt.Sprintf("stembot:user-key:v1:%s", objuuid)
	derived := pbkdf2.Key([]byte(passphrase), []byte(salt), kdfIterations, 32, sha256.New)
	var key [32]byte
	copy(key[:], derived)
	return key
}
