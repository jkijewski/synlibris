// Package secrets encrypts the owner's API keys at rest with a key file that
// only the package user can read (LKP-090, NFR-070). The key file is not in
// the shared folder; a copy of the key, wrapped with the owner's password,
// travels in the database so a restored backup can unlock the API keys again
// (EXP-110).
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"os"
	"sync"

	"golang.org/x/crypto/argon2"
)

// KeyLen is the length of the data key.
const KeyLen = 32

// Box encrypts and decrypts small secrets with AES-256-GCM. Its key can be
// replaced at run time (Adopt) when a restored database brings its own.
type Box struct {
	mu   sync.RWMutex
	key  []byte
	aead cipher.AEAD
	path string // key file, "" for a box built with New
}

// Load reads the key file, creating it (mode 0600) on first use.
func Load(path string) (*Box, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, KeyLen)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, key, 0o600); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if len(key) != KeyLen {
		return nil, errors.New("secrets: key file must hold 32 bytes")
	}
	b, err := New(key)
	if err != nil {
		return nil, err
	}
	b.path = path
	return b, nil
}

// New builds a box from a 32-byte key.
func New(key []byte) (*Box, error) {
	g, err := gcm(key)
	if err != nil {
		return nil, err
	}
	return &Box{key: append([]byte(nil), key...), aead: g}, nil
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// Seal encrypts plain text.
func (b *Box) Seal(plain string) ([]byte, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, []byte(plain), nil), nil
}

// Open decrypts what Seal produced.
func (b *Box) Open(sealed []byte) (string, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return "", errors.New("secrets: too short")
	}
	p, err := b.aead.Open(nil, sealed[:n], sealed[n:], nil)
	return string(p), err
}

// Check returns a fingerprint of the current key: equal fingerprints mean
// the same key. It reveals nothing about the key.
func (b *Box) Check() []byte {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return check(b.key)
}

func check(key []byte) []byte {
	s := sha256.Sum256(append([]byte("synlibris key check\x00"), key...))
	return s[:16]
}

// Adopt replaces the key (and the key file, if the box has one) with key,
// for example the key unwrapped from a restored database.
func (b *Box) Adopt(key []byte) error {
	if len(key) != KeyLen {
		return errors.New("secrets: bad key length")
	}
	g, err := gcm(key)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.path != "" {
		tmp := b.path + ".new"
		if err := os.WriteFile(tmp, key, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, b.path); err != nil {
			return err
		}
	}
	b.key, b.aead = append([]byte(nil), key...), g
	return nil
}

// Argon2id parameters for wrapping, the same as the owner's password hash.
const (
	wrapTime    = 2
	wrapMemory  = 19 * 1024
	wrapThreads = 1
	wrapVersion = 1
)

// Wrap encrypts the current key with a key derived from password. The result
// holds a version byte, the salt, the nonce and the sealed key.
func (b *Box) Wrap(password string) ([]byte, error) {
	b.mu.RLock()
	key := append([]byte(nil), b.key...)
	b.mu.RUnlock()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	g, err := gcm(argon2.IDKey([]byte(password), salt, wrapTime, wrapMemory, wrapThreads, KeyLen))
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte{wrapVersion}, salt...)
	out = append(out, nonce...)
	return g.Seal(out, nonce, key, []byte{wrapVersion}), nil
}

// ErrWrongPassword means a wrapped key does not open with the password.
var ErrWrongPassword = errors.New("secrets: the wrapped key does not open with this password")

// Unwrap returns the key that Wrap sealed with password, and its fingerprint.
func Unwrap(wrapped []byte, password string) (key, fingerprint []byte, err error) {
	if len(wrapped) < 1+16+12 || wrapped[0] != wrapVersion {
		return nil, nil, errors.New("secrets: unknown wrapped key format")
	}
	salt, rest := wrapped[1:17], wrapped[17:]
	g, err := gcm(argon2.IDKey([]byte(password), salt, wrapTime, wrapMemory, wrapThreads, KeyLen))
	if err != nil {
		return nil, nil, err
	}
	n := g.NonceSize()
	if len(rest) < n {
		return nil, nil, ErrWrongPassword
	}
	key, err = g.Open(nil, rest[:n], rest[n:], []byte{wrapVersion})
	if err != nil || len(key) != KeyLen {
		return nil, nil, ErrWrongPassword
	}
	return key, check(key), nil
}

// Hint returns "…a3f9" for display (LKP-090).
func Hint(secret string) string {
	r := []rune(secret)
	if len(r) <= 4 {
		return "…"
	}
	return "…" + string(r[len(r)-4:])
}
