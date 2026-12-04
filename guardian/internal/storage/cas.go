// Package storage holds Guardian's storage abstractions (ObjectStore,
// ArtifactStore) and their filesystem implementations. Both are
// content-addressed: data lives at sha256/ab/cdef... and is written once.
package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
)

type cas struct {
	root string // content root, e.g. <data>/objects
	tmp  string // staging dir on the same filesystem, e.g. <data>/temporary
	max  int64  // maximum bytes per item, 0 = unlimited
}

func newCAS(root, tmp string, max int64) (*cas, error) {
	for _, d := range []string{root, tmp} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
		}
	}
	return &cas{root: root, tmp: tmp, max: max}, nil
}

func (c *cas) path(hash string) (string, error) {
	h, err := hashing.Hex(hash)
	if err != nil {
		return "", err
	}
	return filepath.Join(c.root, "sha256", h[:2], h[2:]), nil
}

type putResult struct {
	hash    string
	size    int64
	created bool
}

// put streams r into staging, verifies the digest (against expected when
// given), then atomically moves it into place. Existing content is kept.
func (c *cas) put(ctx context.Context, expected string, r io.Reader) (putResult, error) {
	if expected != "" {
		if _, err := c.path(expected); err != nil {
			return putResult{}, err
		}
	}
	tmp, err := os.CreateTemp(c.tmp, "upload-*")
	if err != nil {
		return putResult{}, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	var src io.Reader = &ctxReader{ctx: ctx, r: r}
	if c.max > 0 {
		src = io.LimitReader(src, c.max+1)
	}
	hw := hashing.NewWriter()
	n, err := io.Copy(io.MultiWriter(tmp, hw), src)
	if err != nil {
		tmp.Close()
		return putResult{}, err
	}
	if c.max > 0 && n > c.max {
		tmp.Close()
		return putResult{}, gerr.Wrap(gerr.ErrPayloadTooLarge, "limit is %d bytes", c.max)
	}
	sum := hw.Sum()
	if expected != "" && sum != expected {
		tmp.Close()
		return putResult{}, gerr.Wrap(gerr.ErrIntegrityMismatch, "content hashes to %s, not %s", sum, expected)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return putResult{}, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	if err := tmp.Close(); err != nil {
		return putResult{}, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}

	dest, _ := c.path(sum)
	if _, err := os.Stat(dest); err == nil {
		return putResult{hash: sum, size: n, created: false}, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return putResult{}, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	if err := os.Chmod(tmpName, 0o640); err != nil {
		return putResult{}, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	if err := os.Rename(tmpName, dest); err != nil {
		return putResult{}, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	return putResult{hash: sum, size: n, created: true}, nil
}

func (c *cas) open(hash string) (*os.File, error) {
	p, err := c.path(hash)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if os.IsNotExist(err) {
		return nil, gerr.Wrap(gerr.ErrObjectNotFound, "%s", hash)
	}
	if err != nil {
		return nil, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	return f, nil
}

func (c *cas) has(hash string) (bool, error) {
	p, err := c.path(hash)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(p)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
}

func (c *cas) size(hash string) (int64, error) {
	p, err := c.path(hash)
	if err != nil {
		return 0, err
	}
	fi, err := os.Stat(p)
	if os.IsNotExist(err) {
		return 0, gerr.Wrap(gerr.ErrObjectNotFound, "%s", hash)
	}
	if err != nil {
		return 0, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	return fi.Size(), nil
}

func (c *cas) remove(hash string) error {
	p, err := c.path(hash)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	return nil
}

// ctxReader aborts a copy when the request context is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
