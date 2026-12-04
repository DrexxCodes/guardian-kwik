// Package hashing provides incremental SHA-256 helpers that produce
// "sha256:<hex>" digests used for content addressing throughout Guardian.
package hashing

import (
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"os"
	"strings"

	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Prefix is the algorithm prefix of every digest string.
const Prefix = "sha256:"

const hexLen = 64

// Bytes returns the digest of b.
func Bytes(b []byte) string {
	sum := sha256.Sum256(b)
	return Prefix + hex.EncodeToString(sum[:])
}

// Reader hashes r incrementally and returns the digest and byte count.
func Reader(r io.Reader) (string, int64, error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return "", n, err
	}
	return Prefix + hex.EncodeToString(h.Sum(nil)), n, nil
}

// File hashes the file at path without loading it into memory.
func File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	return Reader(f)
}

// Validate reports whether digest is a well-formed "sha256:<64 hex>" string.
func Validate(digest string) error {
	if !strings.HasPrefix(digest, Prefix) {
		return gerr.Wrap(gerr.ErrInvalidInput, "digest must start with %q", Prefix)
	}
	h := digest[len(Prefix):]
	if len(h) != hexLen {
		return gerr.Wrap(gerr.ErrInvalidInput, "digest must have %d hex characters", hexLen)
	}
	for _, c := range h {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return gerr.Wrap(gerr.ErrInvalidInput, "digest must be lowercase hex")
		}
	}
	return nil
}

// Hex returns the hex part of a validated digest.
func Hex(digest string) (string, error) {
	if err := Validate(digest); err != nil {
		return "", err
	}
	return digest[len(Prefix):], nil
}

// Writer is an io.Writer that hashes everything written to it.
type Writer struct {
	h hash.Hash
	n int64
}

// NewWriter returns an empty Writer.
func NewWriter() *Writer { return &Writer{h: sha256.New()} }

// Write implements io.Writer.
func (w *Writer) Write(p []byte) (int, error) {
	w.h.Write(p)
	w.n += int64(len(p))
	return len(p), nil
}

// Sum returns the digest of everything written so far.
func (w *Writer) Sum() string { return Prefix + hex.EncodeToString(w.h.Sum(nil)) }

// Size returns the number of bytes written.
func (w *Writer) Size() int64 { return w.n }
