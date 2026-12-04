// Package jsonstore implements the repository interfaces on atomic JSON
// files. It is Guardian's dependency-free default metadata store; the
// PocketBase adapter is a drop-in replacement behind the same interfaces.
//
// Each collection is one JSON file. Writes happen under an exclusive lock,
// are validated inside the lock (uniqueness checks), and are persisted with
// write-temp-then-rename so a crash never leaves a half-written file.
package jsonstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/drexx-technologies/guardian/pkg/gerr"
)

type collection[R any] struct {
	mu    sync.RWMutex
	path  string
	items map[string]R
}

func openCollection[R any](path string) (*collection[R], error) {
	c := &collection[R]{path: path, items: map[string]R{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(data) == 0) {
		return c, nil
	}
	if err != nil {
		return nil, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	if err := json.Unmarshal(data, &c.items); err != nil {
		return nil, gerr.Wrap(gerr.ErrStorageUnavailable, "corrupt %s: %v", path, err)
	}
	return c, nil
}

func (c *collection[R]) get(id string) (R, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	r, ok := c.items[id]
	return r, ok
}

// list returns all records ordered by id (ids are time-sortable).
func (c *collection[R]) list() []R {
	c.mu.RLock()
	defer c.mu.RUnlock()
	keys := make([]string, 0, len(c.items))
	for k := range c.items {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]R, 0, len(keys))
	for _, k := range keys {
		out = append(out, c.items[k])
	}
	return out
}

// write runs fn on a copy under the exclusive lock. If fn succeeds the copy
// is persisted and swapped in; if not, nothing changes.
func (c *collection[R]) write(fn func(items map[string]R) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := make(map[string]R, len(c.items)+1)
	for k, v := range c.items {
		next[k] = v
	}
	if err := fn(next); err != nil {
		return err
	}
	if err := persist(c.path, next); err != nil {
		return gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	c.items = next
	return nil
}

func persist(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
