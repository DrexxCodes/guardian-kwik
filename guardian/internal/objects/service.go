// Package objects is the application service in front of the content
// addressed object and archive stores.
//
// Objects are addressed by hash and shared across projects, so access is
// gated by capability: uploading needs submit rights (every signed-in user
// has them) and reading needs read rights.
package objects

import (
	"context"
	"io"

	"github.com/drexx-technologies/guardian/internal/auth"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/storage"
	"github.com/drexx-technologies/guardian/pkg/hashing"
)

// Service wraps the stores with authorization.
type Service struct {
	objects   storage.ObjectStore
	artifacts storage.ArtifactStore
	authz     *auth.Authorizer
}

// NewService builds the object service.
func NewService(o storage.ObjectStore, a storage.ArtifactStore, authz *auth.Authorizer) *Service {
	return &Service{objects: o, artifacts: a, authz: authz}
}

// Put stores an object, verifying its content hash.
func (s *Service) Put(ctx context.Context, actor domain.User, hash string, r io.Reader) (bool, error) {
	if err := s.authz.CanAny(ctx, actor, auth.ActionSnapshotSubmit); err != nil {
		return false, err
	}
	return s.objects.Put(ctx, hash, r)
}

// Has reports whether an object exists.
func (s *Service) Has(ctx context.Context, actor domain.User, hash string) (bool, error) {
	if err := s.authz.CanAny(ctx, actor, auth.ActionSnapshotSubmit); err != nil {
		return false, err
	}
	return s.objects.Has(ctx, hash)
}

// Get streams an object.
func (s *Service) Get(ctx context.Context, actor domain.User, hash string) (io.ReadCloser, error) {
	if err := s.authz.CanAny(ctx, actor, auth.ActionSnapshotRead); err != nil {
		return nil, err
	}
	return s.objects.Get(ctx, hash)
}

// Missing returns the subset of hashes the server does not have.
func (s *Service) Missing(ctx context.Context, actor domain.User, hashes []string) ([]string, error) {
	if err := s.authz.CanAny(ctx, actor, auth.ActionSnapshotSubmit); err != nil {
		return nil, err
	}
	missing := make([]string, 0)
	seen := make(map[string]bool, len(hashes))
	for _, h := range hashes {
		if seen[h] {
			continue
		}
		seen[h] = true
		if err := hashing.Validate(h); err != nil {
			return nil, err
		}
		ok, err := s.objects.Has(ctx, h)
		if err != nil {
			return nil, err
		}
		if !ok {
			missing = append(missing, h)
		}
	}
	return missing, nil
}

// PutArchive stores a snapshot archive, verifying its content hash.
func (s *Service) PutArchive(ctx context.Context, actor domain.User, hash string, r io.Reader) (bool, error) {
	if err := s.authz.CanAny(ctx, actor, auth.ActionSnapshotSubmit); err != nil {
		return false, err
	}
	a, err := s.artifacts.Put(ctx, r, storage.ArtifactMetadata{ExpectedHash: hash, Kind: "snapshot-archive"})
	return a.Created, err
}

// HasArchive reports whether an archive exists.
func (s *Service) HasArchive(ctx context.Context, actor domain.User, hash string) (bool, error) {
	if err := s.authz.CanAny(ctx, actor, auth.ActionSnapshotSubmit); err != nil {
		return false, err
	}
	return s.artifacts.Exists(ctx, hash)
}
