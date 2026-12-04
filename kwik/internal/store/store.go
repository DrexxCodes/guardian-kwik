// Package store is Kwik's immutable shared package store.
//
// Layout (default ~/.kwik/store):
//
//	npm/react/18.3.1/...        package contents, files read-only
//	.meta/npm/react/18.3.1.json metadata (integrity, store_id, deps, bin)
//
// One machine, one store, many projects. Nothing in a project may mutate it.
package store

import (
	"context"
	"regexp"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/semver"
)

// Key identifies a package version in an ecosystem.
type Key struct {
	Ecosystem string
	Name      string
	Version   string
}

// String renders name@version.
func (k Key) String() string { return k.Name + "@" + k.Version }

// Meta is persisted beside each stored package.
type Meta struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Integrity            string            `json:"integrity,omitempty"` // registry SRI, as verified
	StoreID              string            `json:"store_id"`            // sha256 of the stored tree
	Source               string            `json:"source,omitempty"`
	Resolved             string            `json:"resolved,omitempty"`
	Dependencies         map[string]string `json:"dependencies,omitempty"`
	OptionalDependencies map[string]string `json:"optional_dependencies,omitempty"`
	OS                   []string          `json:"os,omitempty"`
	CPU                  []string          `json:"cpu,omitempty"`
	Bin                  map[string]string `json:"bin,omitempty"`
	Files                int               `json:"files"`
	Size                 int64             `json:"size"`
}

// PackageArtifact is a package ready to enter the store (Dir is a staging
// directory holding its contents) or one already in it (Dir is the store path).
type PackageArtifact struct {
	Key  Key
	Dir  string
	Meta Meta
}

// PackageStore stores immutable package artifacts.
type PackageStore interface {
	Has(ctx context.Context, key Key) (bool, error)
	// Get returns the stored artifact; kerr.ErrNotInStore if absent.
	Get(ctx context.Context, key Key) (PackageArtifact, error)
	// Put moves a.Dir into the store. Existing content is never replaced.
	Put(ctx context.Context, a PackageArtifact) error
	Remove(ctx context.Context, key Key) error
	List(ctx context.Context, ecosystem string) ([]PackageArtifact, error)
	// Staging returns a fresh empty directory on the store's filesystem.
	Staging() (string, error)
}

var nameRE = regexp.MustCompile(`^(@[A-Za-z0-9~._-]+/)?[A-Za-z0-9~._-]+$`)

// Validate rejects keys that could escape the store or are malformed.
func (k Key) Validate() error {
	if k.Ecosystem == "" || !nameRE.MatchString(k.Ecosystem) {
		return kerr.Wrap(kerr.ErrInvalidInput, "bad ecosystem %q", k.Ecosystem)
	}
	if !nameRE.MatchString(k.Name) || k.Name == "." || k.Name == ".." || len(k.Name) > 214 {
		return kerr.Wrap(kerr.ErrInvalidInput, "bad package name %q", k.Name)
	}
	if _, err := semver.Parse(k.Version); err != nil {
		return kerr.Wrap(kerr.ErrInvalidInput, "bad version %q", k.Version)
	}
	return nil
}
