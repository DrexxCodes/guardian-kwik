package snapshots

import (
	"bytes"
	"context"
	"io"
	"time"

	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/auth"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/ids"
	"github.com/drexx-technologies/guardian/internal/repository"
	"github.com/drexx-technologies/guardian/internal/storage"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// ProjectResolver finds a project and checks an action in one step.
type ProjectResolver interface {
	Resolve(ctx context.Context, actor domain.User, ref string, action auth.Action) (domain.Project, error)
}

// RegisterRequest is the input to Service.Register.
type RegisterRequest struct {
	Version     string
	ArchiveHash string
	MachineID   string
	Manifest    models.Manifest
}

// Service is the server-side snapshot service.
type Service struct {
	repo      repository.SnapshotRepository
	projects  ProjectResolver
	objects   storage.ObjectStore
	artifacts storage.ArtifactStore
	audit     audit.Recorder
	now       func() time.Time
}

// NewService builds the snapshot service.
func NewService(repo repository.SnapshotRepository, projects ProjectResolver, objects storage.ObjectStore, artifacts storage.ArtifactStore, rec audit.Recorder) *Service {
	return &Service{repo: repo, projects: projects, objects: objects, artifacts: artifacts, audit: rec, now: time.Now}
}

// Register records an immutable snapshot after verifying that every object
// and the archive have already been uploaded. The manifest hash is computed
// by the server, never trusted from the client.
func (s *Service) Register(ctx context.Context, actor domain.User, projectRef string, req RegisterRequest) (domain.Snapshot, error) {
	p, err := s.projects.Resolve(ctx, actor, projectRef, auth.ActionSnapshotPush)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if err := ValidateVersion(req.Version); err != nil {
		return domain.Snapshot{}, err
	}
	if err := ValidateManifest(req.Manifest); err != nil {
		return domain.Snapshot{}, err
	}
	if err := hashing.Validate(req.ArchiveHash); err != nil {
		return domain.Snapshot{}, err
	}
	mhash, canon, err := HashManifest(req.Manifest)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if err := s.requireObjects(ctx, req.Manifest); err != nil {
		return domain.Snapshot{}, err
	}
	ok, err := s.artifacts.Exists(ctx, req.ArchiveHash)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if !ok {
		return domain.Snapshot{}, gerr.Wrap(gerr.ErrObjectNotFound, "archive %s has not been uploaded", req.ArchiveHash)
	}
	asize, err := s.artifacts.Size(ctx, req.ArchiveHash)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if _, err := s.objects.Put(ctx, mhash, bytes.NewReader(canon)); err != nil {
		return domain.Snapshot{}, err
	}
	snap := domain.Snapshot{
		ID: ids.New("snap"), ProjectID: p.ID, Version: req.Version, CreatedBy: actor.ID,
		MachineID: req.MachineID, ManifestHash: mhash, ArchiveHash: req.ArchiveHash,
		Size: TotalSize(req.Manifest), ArchiveSize: asize, FileCount: len(req.Manifest.Files),
		CreatedAt: s.now().UTC(),
	}
	if err := s.repo.Create(ctx, snap); err != nil {
		return domain.Snapshot{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, MachineID: req.MachineID, Action: audit.ActionSnapshotCreated, Resource: "snapshot:" + snap.ID})
	return snap, nil
}

func (s *Service) requireObjects(ctx context.Context, m models.Manifest) error {
	seen := make(map[string]bool, len(m.Files))
	missing := 0
	first := ""
	for _, f := range m.Files {
		if seen[f.Hash] {
			continue
		}
		seen[f.Hash] = true
		ok, err := s.objects.Has(ctx, f.Hash)
		if err != nil {
			return err
		}
		if !ok {
			if missing == 0 {
				first = f.Hash
			}
			missing++
		}
	}
	if missing > 0 {
		return gerr.Wrap(gerr.ErrObjectNotFound, "%d objects have not been uploaded (first: %s)", missing, first)
	}
	return nil
}

// List returns a project's snapshots, newest first.
func (s *Service) List(ctx context.Context, actor domain.User, projectRef string) ([]domain.Snapshot, error) {
	p, err := s.projects.Resolve(ctx, actor, projectRef, auth.ActionSnapshotRead)
	if err != nil {
		return nil, err
	}
	return s.repo.ListByProject(ctx, p.ID)
}

// GetByVersion resolves a version string; "latest" is the newest snapshot.
func (s *Service) GetByVersion(ctx context.Context, actor domain.User, projectRef, version string) (domain.Snapshot, error) {
	p, err := s.projects.Resolve(ctx, actor, projectRef, auth.ActionSnapshotRead)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if version == "latest" || version == "" {
		all, err := s.repo.ListByProject(ctx, p.ID)
		if err != nil {
			return domain.Snapshot{}, err
		}
		if len(all) == 0 {
			return domain.Snapshot{}, gerr.Wrap(gerr.ErrSnapshotNotFound, "project %q has no snapshots", p.Slug)
		}
		return all[0], nil
	}
	return s.repo.GetByVersion(ctx, p.ID, version)
}

// Get returns a snapshot the actor may read.
func (s *Service) Get(ctx context.Context, actor domain.User, id string) (domain.Snapshot, error) {
	snap, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if _, err := s.projects.Resolve(ctx, actor, snap.ProjectID, auth.ActionSnapshotRead); err != nil {
		return domain.Snapshot{}, gerr.Wrap(gerr.ErrSnapshotNotFound, "%s", id)
	}
	return snap, nil
}

// Delete removes snapshot metadata. Objects stay until garbage collection.
func (s *Service) Delete(ctx context.Context, actor domain.User, id string) error {
	snap, err := s.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	if _, err := s.projects.Resolve(ctx, actor, snap.ProjectID, auth.ActionSnapshotDelete); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionSnapshotDeleted, Resource: "snapshot:" + id})
	return nil
}

// Manifest streams the canonical manifest JSON of a snapshot.
func (s *Service) Manifest(ctx context.Context, actor domain.User, id string) (io.ReadCloser, error) {
	snap, err := s.Get(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	return s.objects.Get(ctx, snap.ManifestHash)
}

// Archive streams a snapshot's archive and reports its size.
func (s *Service) Archive(ctx context.Context, actor domain.User, id string) (io.ReadCloser, int64, error) {
	snap, err := s.Get(ctx, actor, id)
	if err != nil {
		return nil, 0, err
	}
	rc, err := s.artifacts.Get(ctx, snap.ArchiveHash)
	if err != nil {
		return nil, 0, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionSnapshotDownload, Resource: "snapshot:" + id})
	return rc, snap.ArchiveSize, nil
}
