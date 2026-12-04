package storage

import (
	"context"
	"io"
	"path/filepath"
)

// ObjectStore stores content-addressed file objects.
type ObjectStore interface {
	// Put stores r under hash after verifying the content matches. It
	// reports whether new data was written (false means deduplicated).
	Put(ctx context.Context, hash string, r io.Reader) (created bool, err error)
	Get(ctx context.Context, hash string) (io.ReadCloser, error)
	Has(ctx context.Context, hash string) (bool, error)
}

// ArtifactMetadata describes an artifact being stored.
type ArtifactMetadata struct {
	// ExpectedHash, when set, must match the content or Put fails.
	ExpectedHash string
	Kind         string
}

// Artifact identifies stored content. ID is its content hash.
type Artifact struct {
	ID      string
	Size    int64
	Created bool
}

// ArtifactStore stores archives and packages produced from objects.
type ArtifactStore interface {
	Put(ctx context.Context, r io.Reader, md ArtifactMetadata) (Artifact, error)
	Get(ctx context.Context, id string) (io.ReadCloser, error)
	Exists(ctx context.Context, id string) (bool, error)
	Size(ctx context.Context, id string) (int64, error)
	Delete(ctx context.Context, id string) error
}

// FilesystemObjectStore keeps objects under <data>/objects.
type FilesystemObjectStore struct{ c *cas }

// NewFilesystemObjectStore creates the store. maxBytes limits one object
// (0 = unlimited).
func NewFilesystemObjectStore(dataDir string, maxBytes int64) (*FilesystemObjectStore, error) {
	c, err := newCAS(filepath.Join(dataDir, "objects"), filepath.Join(dataDir, "temporary"), maxBytes)
	if err != nil {
		return nil, err
	}
	return &FilesystemObjectStore{c: c}, nil
}

// Put implements ObjectStore.
func (s *FilesystemObjectStore) Put(ctx context.Context, hash string, r io.Reader) (bool, error) {
	res, err := s.c.put(ctx, hash, r)
	return res.created, err
}

// Get implements ObjectStore.
func (s *FilesystemObjectStore) Get(_ context.Context, hash string) (io.ReadCloser, error) {
	return s.c.open(hash)
}

// Has implements ObjectStore.
func (s *FilesystemObjectStore) Has(_ context.Context, hash string) (bool, error) {
	return s.c.has(hash)
}

// FilesystemArtifactStore keeps archives under <data>/archives.
type FilesystemArtifactStore struct{ c *cas }

// NewFilesystemArtifactStore creates the store.
func NewFilesystemArtifactStore(dataDir string, maxBytes int64) (*FilesystemArtifactStore, error) {
	c, err := newCAS(filepath.Join(dataDir, "archives"), filepath.Join(dataDir, "temporary"), maxBytes)
	if err != nil {
		return nil, err
	}
	return &FilesystemArtifactStore{c: c}, nil
}

// Put implements ArtifactStore.
func (s *FilesystemArtifactStore) Put(ctx context.Context, r io.Reader, md ArtifactMetadata) (Artifact, error) {
	res, err := s.c.put(ctx, md.ExpectedHash, r)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{ID: res.hash, Size: res.size, Created: res.created}, nil
}

// Get implements ArtifactStore.
func (s *FilesystemArtifactStore) Get(_ context.Context, id string) (io.ReadCloser, error) {
	return s.c.open(id)
}

// Exists implements ArtifactStore.
func (s *FilesystemArtifactStore) Exists(_ context.Context, id string) (bool, error) {
	return s.c.has(id)
}

// Size implements ArtifactStore.
func (s *FilesystemArtifactStore) Size(_ context.Context, id string) (int64, error) {
	return s.c.size(id)
}

// Delete implements ArtifactStore.
func (s *FilesystemArtifactStore) Delete(_ context.Context, id string) error {
	return s.c.remove(id)
}
