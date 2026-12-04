// Package auth implements authentication (users, passwords, session tokens)
// and authorization (roles and actions). Role checks live only here, never
// in HTTP handlers.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

// DefaultPBKDF2Iterations follows current OWASP guidance for PBKDF2-SHA256.
const DefaultPBKDF2Iterations = 600_000

// PasswordHasher hashes and verifies passwords. Passwords are never stored
// in plaintext.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) bool
}

// PBKDF2Hasher implements PasswordHasher with PBKDF2-HMAC-SHA256.
type PBKDF2Hasher struct{ Iterations int }

// NewPBKDF2Hasher returns a hasher; iterations <= 0 selects the default.
func NewPBKDF2Hasher(iterations int) PBKDF2Hasher {
	if iterations <= 0 {
		iterations = DefaultPBKDF2Iterations
	}
	return PBKDF2Hasher{Iterations: iterations}
}

// Hash returns "pbkdf2-sha256$iter$salt$key".
func (h PBKDF2Hasher) Hash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, h.Iterations, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", h.Iterations, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// Verify checks password against a hash in constant time.
func (h PBKDF2Hasher) Verify(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter <= 0 {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := enc.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
