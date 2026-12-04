// Package snapshots holds snapshot logic shared by client and server:
// manifest building and validation, the project scanner, the local snapshot
// builder, and the server-side snapshot registration service.
package snapshots

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/drexx-technologies/guardian/internal/safepath"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// ManifestVersion is the manifest format version.
const ManifestVersion = 1

// StateDir is Guardian's per-project state directory. It is never part of a
// snapshot, and manifests may not contain paths under it.
const StateDir = ".guardian"

// NewManifest builds a manifest with files sorted by path.
func NewManifest(files []models.FileEntry) models.Manifest {
	out := make([]models.FileEntry, len(files))
	copy(out, files)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return models.Manifest{Version: ManifestVersion, Files: out}
}

// HashManifest returns the manifest digest and the canonical JSON it was
// computed from. The input is sorted first so equal content always hashes
// equally.
func HashManifest(m models.Manifest) (string, []byte, error) {
	canon := NewManifest(m.Files)
	canon.Version = m.Version
	data, err := json.Marshal(canon)
	if err != nil {
		return "", nil, err
	}
	return hashing.Bytes(data), data, nil
}

// ValidateManifest rejects malformed or dangerous manifests.
func ValidateManifest(m models.Manifest) error {
	if m.Version != ManifestVersion {
		return gerr.Wrap(gerr.ErrInvalidManifest, "unsupported manifest version %d", m.Version)
	}
	if len(m.Files) == 0 {
		return gerr.Wrap(gerr.ErrInvalidManifest, "manifest has no files")
	}
	seen := make(map[string]bool, len(m.Files))
	for _, f := range m.Files {
		clean, err := safepath.Rel(f.Path)
		if err != nil || clean != f.Path || strings.HasSuffix(f.Path, "/") {
			return gerr.Wrap(gerr.ErrInvalidManifest, "bad path %q", f.Path)
		}
		if f.Path == StateDir || strings.HasPrefix(f.Path, StateDir+"/") {
			return gerr.Wrap(gerr.ErrInvalidManifest, "path %q is reserved", f.Path)
		}
		if seen[f.Path] {
			return gerr.Wrap(gerr.ErrInvalidManifest, "duplicate path %q", f.Path)
		}
		seen[f.Path] = true
		if err := hashing.Validate(f.Hash); err != nil {
			return gerr.Wrap(gerr.ErrInvalidManifest, "file %q: %v", f.Path, err)
		}
		if f.Size < 0 {
			return gerr.Wrap(gerr.ErrInvalidManifest, "file %q has a negative size", f.Path)
		}
		if f.Mode > 0o777 {
			return gerr.Wrap(gerr.ErrInvalidManifest, "file %q has unsupported mode bits", f.Path)
		}
	}
	return nil
}

var versionRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$`)

// ValidateVersion checks a human-readable snapshot version.
func ValidateVersion(v string) error {
	if !versionRE.MatchString(v) || v == "latest" {
		return gerr.Wrap(gerr.ErrInvalidInput, "version %q is invalid (letters, digits, '.', '_', '+', '-'; not \"latest\")", v)
	}
	return nil
}

// TotalSize sums file sizes.
func TotalSize(m models.Manifest) int64 {
	var n int64
	for _, f := range m.Files {
		n += f.Size
	}
	return n
}
