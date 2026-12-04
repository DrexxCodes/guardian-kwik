package registry

import (
	"context"
	"io"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/store"
)

// StoreRegistry serves resolution from packages already in the local store.
// It cannot download: anything it resolves is by definition present.
type StoreRegistry struct {
	Store store.PackageStore
}

var _ Registry = StoreRegistry{}

// Resolve implements Registry.
func (s StoreRegistry) Resolve(ctx context.Context, name, spec string) (PackageMetadata, error) {
	if err := CheckSpec(spec); err != nil {
		return PackageMetadata{}, err
	}
	all, err := s.Store.List(ctx, "npm")
	if err != nil {
		return PackageMetadata{}, err
	}
	byVer := map[string]store.PackageArtifact{}
	var versions []string
	for _, a := range all {
		if a.Key.Name == name {
			byVer[a.Key.Version] = a
			versions = append(versions, a.Key.Version)
		}
	}
	if len(versions) == 0 {
		return PackageMetadata{}, kerr.Wrap(kerr.ErrNotInStore, "%s is not in the local store", name)
	}
	// The store has no dist-tags; "latest" means the highest stored version.
	v, err := SelectVersion(name, spec, versions, nil)
	if err != nil && (spec == "" || spec == "latest") {
		v, err = SelectVersion(name, "*", versions, nil)
	}
	if err != nil {
		if kerr.Code(err) == "version_not_found" {
			return PackageMetadata{}, kerr.Wrap(kerr.ErrNotInStore, "no stored version of %s matches %q", name, spec)
		}
		return PackageMetadata{}, err
	}
	m := byVer[v].Meta
	return PackageMetadata{
		Name: name, Version: v, Integrity: m.Integrity, Resolved: m.Resolved, Source: "store",
		Dependencies: m.Dependencies, OptionalDependencies: m.OptionalDependencies,
		OS: m.OS, CPU: m.CPU, Bin: m.Bin,
	}, nil
}

// Download implements Registry; the store never re-downloads.
func (s StoreRegistry) Download(_ context.Context, pkg PackageMetadata) (io.ReadCloser, error) {
	return nil, kerr.Wrap(kerr.ErrNotInStore, "%s@%s must be downloaded, but the registry is offline", pkg.Name, pkg.Version)
}
