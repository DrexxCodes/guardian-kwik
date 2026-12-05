package snapshots

import (
	"context"
	"errors"

	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/auth"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/ids"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// RegisterRequest is the input to Service.Register (a creator publishing a
// version).
type RegisterRequest struct {
	Version     string // final version name; the client has already applied the channel suffix
	Channel     string // alpha, beta, rc or prime (empty = prime)
	Message     string
	ArchiveHash string
	MachineID   string
	Manifest    models.Manifest
	// Force replaces an existing version of the same name; the old snapshot is
	// kept as a bumped version. Without it a taken name gets -a, -b, ... .
	Force bool
	// Approves is the id of a pending submission this push accepts.
	Approves string
}

// RegisterResult is what Register created.
type RegisterResult struct {
	Snapshot domain.Snapshot
	// RenamedFrom is the requested version when it was taken and a -a, -b, ...
	// suffix was added instead.
	RenamedFrom string
	// Bumped is the version a forced push replaced, if any.
	Bumped *domain.Bumped
}

// Register records an immutable snapshot as a new version after verifying
// that every object and the archive have already been uploaded. The manifest
// hash is computed by the server, never trusted from the client. Only the
// project creator may publish versions; contributors use Submit.
func (s *Service) Register(ctx context.Context, actor domain.User, projectRef string, req RegisterRequest) (RegisterResult, error) {
	p, err := s.projects.Resolve(ctx, actor, projectRef, auth.ActionSnapshotPush)
	if err != nil {
		return RegisterResult{}, err
	}
	ch, ok := domain.ParseChannel(req.Channel)
	if !ok {
		return RegisterResult{}, gerr.Wrap(gerr.ErrInvalidInput, "unknown channel %q (use alpha, beta, rc or prime)", req.Channel)
	}
	if err := ValidateVersion(req.Version); err != nil {
		return RegisterResult{}, err
	}
	msg, err := cleanMessage(req.Message)
	if err != nil {
		return RegisterResult{}, err
	}
	var approved *domain.Submission
	if req.Approves != "" {
		sub, err := s.submissions.GetByID(ctx, req.Approves)
		if err != nil || sub.ProjectID != p.ID {
			return RegisterResult{}, gerr.Wrap(gerr.ErrSubmissionNotFound, "%s", req.Approves)
		}
		if sub.Status != domain.SubmissionPending {
			return RegisterResult{}, gerr.Wrap(gerr.ErrSubmissionClosed, "contribution #%d is already %s", sub.Seq, sub.Status)
		}
		approved = &sub
	}
	mhash, asize, err := s.prepare(ctx, req.ArchiveHash, req.Manifest)
	if err != nil {
		return RegisterResult{}, err
	}
	snap := domain.Snapshot{
		ID: ids.New("snap"), ProjectID: p.ID, Version: req.Version, CreatedBy: actor.ID,
		MachineID: req.MachineID, ManifestHash: mhash, ArchiveHash: req.ArchiveHash,
		Size: TotalSize(req.Manifest), ArchiveSize: asize, FileCount: len(req.Manifest.Files),
		CreatedAt: s.now().UTC(), Channel: ch, Message: msg,
	}
	res, err := s.place(ctx, actor, snap, req.Force)
	if err != nil {
		return RegisterResult{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, MachineID: req.MachineID, Action: audit.ActionSnapshotCreated, Resource: "snapshot:" + res.Snapshot.ID})
	if res.Bumped != nil {
		s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionSnapshotBumped, Resource: "snapshot:" + res.Bumped.Snapshot.ID})
	}
	if approved != nil {
		approved.Status, approved.ApprovedVersion = domain.SubmissionApproved, res.Snapshot.Version
		approved.ResolvedBy, approved.ResolvedByName, approved.ResolvedAt = actor.ID, actor.Username, s.now().UTC()
		if err := s.submissions.Update(ctx, *approved); err != nil {
			return RegisterResult{}, err
		}
		s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionSubmissionApproved, Resource: "submission:" + approved.ID})
	}
	return res, nil
}

// place stores snap under its version. If the version is taken it either
// replaces it (force: the old snapshot becomes a bumped version) or picks
// the first free version-a, version-b, ... .
func (s *Service) place(ctx context.Context, actor domain.User, snap domain.Snapshot, force bool) (RegisterResult, error) {
	err := s.repo.Create(ctx, snap)
	if err == nil {
		return RegisterResult{Snapshot: snap}, nil
	}
	if !errors.Is(err, gerr.ErrVersionExists) {
		return RegisterResult{}, err
	}
	requested := snap.Version
	if !force {
		for n := 1; n < 100000; n++ {
			snap.Version = requested + "-" + Suffix(n)
			if err := ValidateVersion(snap.Version); err != nil {
				return RegisterResult{}, err
			}
			err := s.repo.Create(ctx, snap)
			if err == nil {
				return RegisterResult{Snapshot: snap, RenamedFrom: requested}, nil
			}
			if !errors.Is(err, gerr.ErrVersionExists) {
				return RegisterResult{}, err
			}
		}
		return RegisterResult{}, gerr.Wrap(gerr.ErrVersionExists, "%q", requested)
	}
	old, err := s.repo.GetByVersion(ctx, snap.ProjectID, requested)
	if err != nil {
		return RegisterResult{}, err
	}
	b, err := s.bumped.Create(ctx, domain.Bumped{
		ID: ids.New("bmp"), ProjectID: snap.ProjectID, Snapshot: old, BumpedBy: actor.ID, BumpedName: actor.Username,
		BumpedAt: s.now().UTC(), ReplacedBy: snap.ID,
	})
	if err != nil {
		return RegisterResult{}, err
	}
	if err := s.repo.Delete(ctx, old.ID); err != nil {
		_ = s.bumped.Delete(ctx, b.ID)
		return RegisterResult{}, err
	}
	if err := s.repo.Create(ctx, snap); err != nil {
		// Put everything back: a failed force push must not lose the old version.
		_ = s.repo.Create(ctx, old)
		_ = s.bumped.Delete(ctx, b.ID)
		return RegisterResult{}, err
	}
	return RegisterResult{Snapshot: snap, Bumped: &b}, nil
}
