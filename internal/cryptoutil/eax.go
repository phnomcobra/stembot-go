// Package cryptoutil implements the AES-256-EAX authenticated encryption
// used for the wire protocol and local key storage, matching the semantics
// of stembot-rust's `eax` crate and stembot-python's PyCryptodome
// AES.MODE_EAX (both implement the standard EAX construction from Bellare,
// Rogaway & Wagner, so ciphertext/tag layout is interoperable).
package cryptoutil

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"fmt"
)

const (
	blockSize = aes.BlockSize // 16
	// NonceSize is the size, in bytes, of the EAX nonce used by this
	// application (matches the Rust/Python implementations' 16-byte nonce).
	NonceSize = 16
	// TagSize is the size, in bytes, of the EAX authentication tag.
	TagSize = blockSize
)

// cmac computes AES-CMAC (NIST SP 800-38B / RFC 4493) over msg using block.
func cmac(block cipher.Block, msg []byte) []byte {
	k1, k2 := subkeys(block)

	var zero [blockSize]byte
	c := zero[:]

	n := len(msg)
	numBlocks := (n + blockSize - 1) / blockSize
	complete := n > 0 && n%blockSize == 0

	if numBlocks == 0 {
		// Empty message: single padded block.
		last := padBlock(nil)
		xorInto(last, k2)
		c = encryptBlock(block, xorBytes(c, last))
		return c
	}

	for i := 0; i < numBlocks-1; i++ {
		chunk := msg[i*blockSize : (i+1)*blockSize]
		c = encryptBlock(block, xorBytes(c, chunk))
	}

	lastChunk := msg[(numBlocks-1)*blockSize:]
	var last []byte
	if complete {
		last = append([]byte(nil), lastChunk...)
		xorInto(last, k1)
	} else {
		last = padBlock(lastChunk)
		xorInto(last, k2)
	}
	c = encryptBlock(block, xorBytes(c, last))
	return c
}

func subkeys(block cipher.Block) (k1, k2 []byte) {
	var zero [blockSize]byte
	l := encryptBlock(block, zero[:])
	k1 = shiftLeftXorRb(l)
	k2 = shiftLeftXorRb(k1)
	return k1, k2
}

// shiftLeftXorRb left-shifts a 16-byte block by one bit and conditionally
// XORs the NIST Rb constant (0x87 in the low byte) per SP 800-38B.
func shiftLeftXorRb(in []byte) []byte {
	out := make([]byte, blockSize)
	var carry byte
	msb := in[0]&0x80 != 0
	for i := blockSize - 1; i >= 0; i-- {
		out[i] = (in[i] << 1) | carry
		carry = (in[i] & 0x80) >> 7
	}
	if msb {
		out[blockSize-1] ^= 0x87
	}
	return out
}

func padBlock(in []byte) []byte {
	out := make([]byte, blockSize)
	copy(out, in)
	out[len(in)] = 0x80
	return out
}

func xorBytes(a, b []byte) []byte {
	out := make([]byte, len(a))
	for i := range a {
		out[i] = a[i] ^ b[i]
	}
	return out
}

func xorInto(dst, src []byte) {
	for i := range dst {
		dst[i] ^= src[i]
	}
}

func encryptBlock(block cipher.Block, in []byte) []byte {
	out := make([]byte, blockSize)
	block.Encrypt(out, in)
	return out
}

// omac computes EAX's OMAC_t(msg) = CMAC(key, encode(t) || msg), where
// encode(t) is a full zero block with its last byte set to t.
func omac(block cipher.Block, t byte, msg []byte) []byte {
	prefixed := make([]byte, blockSize+len(msg))
	prefixed[blockSize-1] = t
	copy(prefixed[blockSize:], msg)
	return cmac(block, prefixed)
}

// Encrypt encrypts plaintext with AES-256-EAX using key (32 bytes).
// Returns (nonce, tag, ciphertext); all three are required to decrypt.
func Encrypt(key [32]byte, plaintext []byte) (nonce [NonceSize]byte, tag []byte, ciphertext []byte, err error) {
	if _, err = randRead(nonce[:]); err != nil {
		return nonce, nil, nil, err
	}
	tag, ciphertext, err = encryptWithNonce(key, nonce[:], plaintext)
	return nonce, tag, ciphertext, err
}

func encryptWithNonce(key [32]byte, nonce, plaintext []byte) (tag []byte, ciphertext []byte, err error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, nil, fmt.Errorf("cryptoutil: bad key length: %w", err)
	}

	n := omac(block, 0, nonce)
	h := omac(block, 1, nil) // no associated data is ever used by this protocol

	ctr := cipher.NewCTR(block, n)
	ciphertext = make([]byte, len(plaintext))
	ctr.XORKeyStream(ciphertext, plaintext)

	c := omac(block, 2, ciphertext)

	tag = make([]byte, blockSize)
	for i := 0; i < blockSize; i++ {
		tag[i] = n[i] ^ h[i] ^ c[i]
	}
	return tag, ciphertext, nil
}

// Decrypt decrypts ciphertext with AES-256-EAX using key, nonce, and tag.
// Returns an error if MAC verification fails.
func Decrypt(key [32]byte, nonce, tag, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("cryptoutil: bad key length: %w", err)
	}
	if len(tag) != blockSize {
		return nil, fmt.Errorf("cryptoutil: invalid tag length: expected %d bytes, got %d", blockSize, len(tag))
	}

	n := omac(block, 0, nonce)
	h := omac(block, 1, nil)
	c := omac(block, 2, ciphertext)

	expected := make([]byte, blockSize)
	for i := 0; i < blockSize; i++ {
		expected[i] = n[i] ^ h[i] ^ c[i]
	}
	if subtle.ConstantTimeCompare(expected, tag) != 1 {
		return nil, fmt.Errorf("cryptoutil: decryption or MAC verification failed")
	}

	ctr := cipher.NewCTR(block, n)
	plaintext := make([]byte, len(ciphertext))
	ctr.XORKeyStream(plaintext, ciphertext)
	return plaintext, nil
}
