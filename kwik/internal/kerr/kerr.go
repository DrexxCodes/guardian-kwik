// Package kerr defines Kwik's typed errors.
package kerr

import (
	"errors"
	"fmt"
)

// Typed errors used across Kwik.
var (
	ErrInvalidInput        = errors.New("invalid input")
	ErrNoProject           = errors.New("no package.json found")
	ErrPackageNotFound     = errors.New("package not found")
	ErrVersionNotFound     = errors.New("version not found")
	ErrNotInStore          = errors.New("not in the Kwik store")
	ErrIntegrityMismatch   = errors.New("integrity mismatch")
	ErrUnsupportedSpec     = errors.New("unsupported dependency specifier")
	ErrLockOutOfDate       = errors.New("lockfile is out of date")
	ErrRegistryUnavailable = errors.New("registry unavailable")
	ErrUnsafeArchive       = errors.New("unsafe package archive")
	ErrOffline             = errors.New("offline: package is not available locally")
	ErrCancelled           = errors.New("cancelled")
	ErrRuntimeNotInstalled = errors.New("runtime is not installed")
	ErrScriptNotFound      = errors.New("script not found")
)

type detailed struct {
	base   error
	detail string
}

func (d *detailed) Error() string { return d.base.Error() + ": " + d.detail }
func (d *detailed) Unwrap() error { return d.base }

// Wrap attaches detail to a sentinel; errors.Is still matches.
func Wrap(sentinel error, format string, args ...any) error {
	return &detailed{base: sentinel, detail: fmt.Sprintf(format, args...)}
}

var codes = []struct {
	code string
	err  error
}{
	{"invalid_input", ErrInvalidInput}, {"no_project", ErrNoProject},
	{"package_not_found", ErrPackageNotFound}, {"version_not_found", ErrVersionNotFound},
	{"not_in_store", ErrNotInStore}, {"integrity_mismatch", ErrIntegrityMismatch},
	{"unsupported_spec", ErrUnsupportedSpec}, {"lock_out_of_date", ErrLockOutOfDate},
	{"registry_unavailable", ErrRegistryUnavailable}, {"unsafe_archive", ErrUnsafeArchive},
	{"offline", ErrOffline}, {"cancelled", ErrCancelled},
	{"runtime_not_installed", ErrRuntimeNotInstalled}, {"script_not_found", ErrScriptNotFound},
}

// Code returns a stable machine code for err.
func Code(err error) string {
	for _, c := range codes {
		if errors.Is(err, c.err) {
			return c.code
		}
	}
	return "internal"
}
