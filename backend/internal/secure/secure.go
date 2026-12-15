// Package secure encrypts the personal data Fistbump keeps about the person (the intelligence tables).
// The pure-Go SQLite driver has no whole-file encryption, so each sensitive row is sealed on its own
// with AES-256-GCM before it reaches the database. Only ids, kinds and timestamps stay readable.
package secure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// KeySize is the length of the data key in bytes.
const KeySize = 32

// ErrCorrupt means a sealed value was too short, was altered, or was sealed under another key.
var ErrCorrupt = errors.New("sealed value cannot be opened with this key")

// Cipher seals and opens values under one data key.
type Cipher struct {
	aead cipher.AEAD
	mac  []byte
}

// New builds a Cipher from a 32-byte key.
func New(key []byte) (*Cipher, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("data key must be %d bytes, got %d", KeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// A separate subkey for lookup hashes, so one key is never used for two jobs.
	m := hmac.New(sha256.New, key)
	m.Write([]byte("fistbump/lookup-hash/v1"))
	return &Cipher{aead: aead, mac: m.Sum(nil)}, nil
}

// Ephemeral returns a Cipher with a random key that lives only in memory. Tests use it; data sealed
// under it cannot be read after the process ends.
func Ephemeral() *Cipher {
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	c, err := New(key)
	if err != nil {
		panic(err)
	}
	return c
}

// Seal encrypts plain. The result is nonce || ciphertext || tag, and differs on every call.
func (c *Cipher) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, plain, nil), nil
}

// Open decrypts a value made by Seal.
func (c *Cipher) Open(sealed []byte) ([]byte, error) {
	n := c.aead.NonceSize()
	if len(sealed) < n+c.aead.Overhead() {
		return nil, ErrCorrupt
	}
	plain, err := c.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return nil, ErrCorrupt
	}
	return plain, nil
}

// Lookup returns a stable keyed hash of a value, so a row can be found or kept unique by something
// like a skill name without storing the name in the clear. Case and outer spaces do not matter.
func (c *Cipher) Lookup(parts ...string) string {
	m := hmac.New(sha256.New, c.mac)
	for _, p := range parts {
		m.Write([]byte(strings.ToLower(strings.TrimSpace(p))))
		m.Write([]byte{0})
	}
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// ParseKey reads a base64 data key such as the Tauri host passes in FISTBUMP_DATA_KEY.
func ParseKey(s string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("data key is not valid base64: %w", err)
	}
	if len(key) != KeySize {
		return nil, fmt.Errorf("data key must be %d bytes, got %d", KeySize, len(key))
	}
	return key, nil
}

// KeyFileName is the fallback key file inside the data directory.
const KeyFileName = "intelligence.key"

// LoadKey returns the data key. The host passes it from the operating system keychain; when it does
// not (running the backend by hand, tests, a keychain that is unavailable), a key file in the data
// directory is read, or created with owner-only permissions. The file protects the data less than the
// keychain does, because it sits next to the database; the second return value reports which was used.
func LoadKey(fromHost, dataDir string) (key []byte, source string, err error) {
	if strings.TrimSpace(fromHost) != "" {
		key, err = ParseKey(fromHost)
		return key, "keychain", err
	}
	path := filepath.Join(dataDir, KeyFileName)
	if raw, readErr := os.ReadFile(path); readErr == nil {
		key, err = ParseKey(string(raw))
		return key, "file", err
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return nil, "", readErr
	}
	key = make([]byte, KeySize)
	if _, err = rand.Read(key); err != nil {
		return nil, "", err
	}
	encoded := base64.StdEncoding.EncodeToString(key)
	if err = os.WriteFile(path, []byte(encoded+"\n"), 0o600); err != nil {
		return nil, "", err
	}
	return key, "file", nil
}
