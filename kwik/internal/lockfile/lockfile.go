// Package lockfile reads and writes kwik.lock and kwik.yaml.
//
// kwik.lock is deterministic JSON keyed by node_modules path:
//
//	{"lock_version":1,"packages":{"npm":{"react":{...},"a/node_modules/react":{...}}}}
//
// package.json stays the source of truth for what a project wants. The lock
// records what was resolved, so installs are reproducible and offline-able.
package lockfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/drexx-technologies/kwik/internal/kerr"
)

// FileName is the lockfile name.
const FileName = "kwik.lock"

// Entry is one resolved package placement.
type Entry struct {
	Version              string            `json:"version"`
	Integrity            string            `json:"integrity,omitempty"`
	StoreID              string            `json:"store_id,omitempty"`
	Source               string            `json:"source,omitempty"`
	Resolved             string            `json:"resolved,omitempty"`
	Dependencies         map[string]string `json:"dependencies,omitempty"`
	OptionalDependencies map[string]string `json:"optional_dependencies,omitempty"`
}

// Lock is the in-memory kwik.lock.
type Lock struct {
	// Packages maps node_modules path ("react", "a/node_modules/react") to entry.
	Packages map[string]Entry
}

type onDisk struct {
	LockVersion int                         `json:"lock_version"`
	Packages    map[string]map[string]Entry `json:"packages"`
}

// New returns an empty lock.
func New() *Lock { return &Lock{Packages: map[string]Entry{}} }

// Marshal renders the lock deterministically.
func (l *Lock) Marshal() ([]byte, error) {
	d := onDisk{LockVersion: 1, Packages: map[string]map[string]Entry{"npm": l.Packages}}
	if d.Packages["npm"] == nil {
		d.Packages["npm"] = map[string]Entry{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Parse reads kwik.lock bytes.
func Parse(data []byte) (*Lock, error) {
	var d onDisk
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "kwik.lock is not valid: %v", err)
	}
	if d.LockVersion != 1 {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "unsupported kwik.lock version %d", d.LockVersion)
	}
	l := New()
	for k, e := range d.Packages["npm"] {
		l.Packages[k] = e
	}
	return l, nil
}

// Read loads dir/kwik.lock. A missing file returns (nil, nil).
func Read(dir string) (*Lock, error) {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Write saves dir/kwik.lock atomically. It reports whether content changed.
func Write(dir string, l *Lock) (bool, error) {
	data, err := l.Marshal()
	if err != nil {
		return false, err
	}
	p := filepath.Join(dir, FileName)
	if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, data) {
		return false, nil
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, p)
}
