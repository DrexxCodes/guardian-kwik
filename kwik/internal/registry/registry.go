// Package registry abstracts where Kwik learns about and downloads packages.
//
// Implementations: NPM (HTTP registry), StoreRegistry (offline, serves what
// is already in the local store) and Chain (first success wins). A Guardian
// backed registry can be added later without touching callers.
package registry

import (
	"context"
	"io"
	"regexp"
	"strings"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/semver"
)

// PackageMetadata describes one concrete package version.
type PackageMetadata struct {
	Name                 string
	Version              string
	Integrity            string // SRI string, may be empty
	Resolved             string // tarball URL
	Source               string // "npm", "store", ...
	Dependencies         map[string]string
	OptionalDependencies map[string]string
	OS                   []string
	CPU                  []string
	Bin                  map[string]string
}

// Registry resolves specs to versions and downloads tarballs.
type Registry interface {
	// Resolve maps a spec (exact version, range or dist-tag; "" means latest)
	// to a concrete version. Errors: ErrPackageNotFound, ErrVersionNotFound,
	// ErrUnsupportedSpec, ErrRegistryUnavailable, ErrOffline.
	Resolve(ctx context.Context, name, spec string) (PackageMetadata, error)
	// Download returns the .tgz stream for pkg. The caller verifies integrity.
	Download(ctx context.Context, pkg PackageMetadata) (io.ReadCloser, error)
}

var shorthandRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(#.*)?$`)

// CheckSpec returns ErrUnsupportedSpec for git, file, workspace, alias and
// URL specs, which Kwik v0.1 does not install.
func CheckSpec(spec string) error {
	spec = strings.TrimSpace(spec)
	for _, p := range []string{"git+", "git:", "git@", "github:", "gitlab:", "bitbucket:", "file:", "link:", "workspace:", "npm:", "http:", "https:", "portal:", "patch:"} {
		if strings.HasPrefix(spec, p) {
			return kerr.Wrap(kerr.ErrUnsupportedSpec, "%q is not supported in this version", spec)
		}
	}
	if shorthandRE.MatchString(spec) {
		return kerr.Wrap(kerr.ErrUnsupportedSpec, "%q (GitHub shorthand) is not supported in this version", spec)
	}
	return nil
}

// SelectVersion applies npm's selection rules to the available versions.
// tags maps dist-tag to version. Exact specs never fall back to another
// version.
func SelectVersion(name, spec string, versions []string, tags map[string]string) (string, error) {
	spec = strings.TrimSpace(spec)
	if err := CheckSpec(spec); err != nil {
		return "", err
	}
	has := make(map[string]bool, len(versions))
	for _, v := range versions {
		has[v] = true
	}
	if spec == "" {
		spec = "latest"
	}
	if semver.IsExact(spec) {
		v := strings.TrimPrefix(strings.TrimPrefix(spec, "="), "v")
		if !has[v] {
			return "", kerr.Wrap(kerr.ErrVersionNotFound, "%s@%s does not exist", name, spec)
		}
		return v, nil
	}
	if rng, err := semver.ParseRange(spec); err == nil {
		// npm prefers the "latest" tag when it satisfies the range.
		if lv, ok := tags["latest"]; ok && has[lv] {
			if pv, err := semver.Parse(lv); err == nil && rng.Satisfies(pv) {
				return lv, nil
			}
		}
		if v, ok := semver.MaxSatisfying(versions, rng); ok {
			return v, nil
		}
		return "", kerr.Wrap(kerr.ErrVersionNotFound, "no version of %s satisfies %q", name, spec)
	}
	if v, ok := tags[spec]; ok && has[v] {
		return v, nil
	}
	return "", kerr.Wrap(kerr.ErrVersionNotFound, "%s has no version or tag %q", name, spec)
}

// Chain tries registries in order.
type Chain []Registry

// Resolve returns the first successful result. Not-found style errors fall
// through to the next registry; the last error is returned if all fail.
func (c Chain) Resolve(ctx context.Context, name, spec string) (PackageMetadata, error) {
	var last error = kerr.Wrap(kerr.ErrPackageNotFound, "%s", name)
	for _, r := range c {
		m, err := r.Resolve(ctx, name, spec)
		if err == nil {
			return m, nil
		}
		if kerr.Code(err) == "unsupported_spec" {
			return PackageMetadata{}, err
		}
		last = err
	}
	return PackageMetadata{}, last
}

// Download tries each registry until one succeeds.
func (c Chain) Download(ctx context.Context, pkg PackageMetadata) (io.ReadCloser, error) {
	var last error = kerr.Wrap(kerr.ErrRegistryUnavailable, "no registry can download %s@%s", pkg.Name, pkg.Version)
	for _, r := range c {
		rc, err := r.Download(ctx, pkg)
		if err == nil {
			return rc, nil
		}
		last = err
	}
	return nil, last
}

// Offline is a Registry that refuses every request. It is used for
// "kwik install --ci" (lockfile only) and "--offline" fallbacks.
type Offline struct{ Reason error }

// Resolve implements Registry.
func (o Offline) Resolve(_ context.Context, name, spec string) (PackageMetadata, error) {
	if o.Reason != nil {
		return PackageMetadata{}, o.Reason
	}
	return PackageMetadata{}, kerr.Wrap(kerr.ErrOffline, "cannot resolve %s@%s while offline", name, spec)
}

// Download implements Registry.
func (o Offline) Download(_ context.Context, pkg PackageMetadata) (io.ReadCloser, error) {
	return nil, kerr.Wrap(kerr.ErrOffline, "cannot download %s@%s while offline", pkg.Name, pkg.Version)
}
