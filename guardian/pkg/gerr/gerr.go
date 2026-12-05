// Package gerr defines Guardian's typed errors.
//
// Sentinels are shared by the server, the protocol layer and clients so an
// error can cross a network boundary (as a code plus message) and still be
// matched on the other side with errors.Is.
package gerr

import (
	"errors"
	"fmt"
)

// Typed errors used across Guardian.
var (
	ErrInvalidInput           = errors.New("invalid input")
	ErrProjectNotFound        = errors.New("project not found")
	ErrProjectExists          = errors.New("project already exists")
	ErrSnapshotNotFound       = errors.New("snapshot not found")
	ErrVersionExists          = errors.New("version already exists")
	ErrObjectNotFound         = errors.New("object not found")
	ErrPackageNotFound        = errors.New("package not found")
	ErrAuthenticationRequired = errors.New("authentication required")
	ErrInvalidCredentials     = errors.New("invalid credentials")
	ErrPermissionDenied       = errors.New("permission denied")
	ErrIntegrityMismatch      = errors.New("integrity mismatch")
	ErrInvalidManifest        = errors.New("invalid manifest")
	ErrStorageUnavailable     = errors.New("storage unavailable")
	ErrUnsafeArchive          = errors.New("unsafe archive")
	ErrUserExists             = errors.New("user already exists")
	ErrPayloadTooLarge        = errors.New("payload too large")
	ErrNotInitialized         = errors.New("not a guardian project")
	ErrNoServer               = errors.New("no guardian server configured")
	ErrServerUnreachable      = errors.New("server unreachable")
	ErrLocalModifications     = errors.New("local modifications detected")
	ErrSubmissionNotFound     = errors.New("submission not found")
	ErrSubmissionClosed       = errors.New("submission already resolved")
	ErrBumpedNotFound         = errors.New("bumped version not found")
)

var registry = []struct {
	code string
	err  error
}{
	{"invalid_input", ErrInvalidInput},
	{"project_not_found", ErrProjectNotFound},
	{"project_exists", ErrProjectExists},
	{"snapshot_not_found", ErrSnapshotNotFound},
	{"version_exists", ErrVersionExists},
	{"object_not_found", ErrObjectNotFound},
	{"package_not_found", ErrPackageNotFound},
	{"authentication_required", ErrAuthenticationRequired},
	{"invalid_credentials", ErrInvalidCredentials},
	{"permission_denied", ErrPermissionDenied},
	{"integrity_mismatch", ErrIntegrityMismatch},
	{"invalid_manifest", ErrInvalidManifest},
	{"storage_unavailable", ErrStorageUnavailable},
	{"unsafe_archive", ErrUnsafeArchive},
	{"user_exists", ErrUserExists},
	{"payload_too_large", ErrPayloadTooLarge},
	{"not_initialized", ErrNotInitialized},
	{"no_server", ErrNoServer},
	{"server_unreachable", ErrServerUnreachable},
	{"local_modifications", ErrLocalModifications},
	{"submission_not_found", ErrSubmissionNotFound},
	{"submission_closed", ErrSubmissionClosed},
	{"bumped_not_found", ErrBumpedNotFound},
}

// Code returns the stable wire code for err, or "internal" if err is not a
// known Guardian error.
func Code(err error) string {
	for _, e := range registry {
		if errors.Is(err, e.err) {
			return e.code
		}
	}
	return "internal"
}

type detailed struct {
	base   error
	detail string
}

func (d *detailed) Error() string { return d.base.Error() + ": " + d.detail }
func (d *detailed) Unwrap() error { return d.base }

// Wrap attaches human-readable detail to a sentinel. errors.Is still matches.
func Wrap(sentinel error, format string, args ...any) error {
	return &detailed{base: sentinel, detail: fmt.Sprintf(format, args...)}
}

type remote struct {
	base error
	msg  string
}

func (r *remote) Error() string { return r.msg }
func (r *remote) Unwrap() error { return r.base }

// FromCode rebuilds a typed error from a wire code and message.
func FromCode(code, message string) error {
	for _, e := range registry {
		if e.code != code {
			continue
		}
		if message == "" || message == e.err.Error() {
			return e.err
		}
		return &remote{base: e.err, msg: message}
	}
	if message == "" {
		message = "unknown error"
	}
	return errors.New(message)
}
