package snapshots

import (
	"context"
	"fmt"

	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/auth"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/ids"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// SubmitRequest is a contributor handing a snapshot to the creator.
type SubmitRequest struct {
	ArchiveHash     string
	MachineID       string
	Message         string
	ProposedVersion string // optional suggestion; the creator decides the real version
	Manifest        models.Manifest
}

// submissionView presents a submission's snapshot like a version so that the
// existing manifest, archive, pull and restore paths work on it unchanged.
func submissionView(sub domain.Submission) domain.Snapshot {
	v := sub.Snapshot
	v.ID = sub.ID
	v.Version = fmt.Sprintf("pending#%d", sub.Seq)
	return v
}

// Submit records a contributor's push as a pending submission. It never
// creates a version. Sending the same content twice returns the first.
func (s *Service) Submit(ctx context.Context, actor domain.User, projectRef string, req SubmitRequest) (domain.Submission, error) {
	p, err := s.projects.Resolve(ctx, actor, projectRef, auth.ActionSnapshotSubmit)
	if err != nil {
		return domain.Submission{}, err
	}
	if auth.RoleOf(actor, p) == domain.RoleCreator {
		return domain.Submission{}, gerr.Wrap(gerr.ErrInvalidInput, "you are the creator of %q: push your snapshot as a version instead of submitting it", p.Slug)
	}
	if req.ProposedVersion != "" {
		if err := ValidateVersion(req.ProposedVersion); err != nil {
			return domain.Submission{}, err
		}
	}
	msg, err := cleanMessage(req.Message)
	if err != nil {
		return domain.Submission{}, err
	}
	mhash, asize, err := s.prepare(ctx, req.ArchiveHash, req.Manifest)
	if err != nil {
		return domain.Submission{}, err
	}
	existing, err := s.submissions.ListByProject(ctx, p.ID)
	if err != nil {
		return domain.Submission{}, err
	}
	for _, e := range existing {
		if e.Author == actor.ID && e.Status == domain.SubmissionPending && e.Snapshot.ManifestHash == mhash {
			return e, nil
		}
	}
	base := ""
	if versions, err := s.repo.ListByProject(ctx, p.ID); err == nil && len(versions) > 0 {
		base = versions[0].Version
	}
	id := ids.New("sub")
	now := s.now().UTC()
	sub, err := s.submissions.Create(ctx, domain.Submission{
		ID: id, ProjectID: p.ID, Author: actor.ID, AuthorName: actor.Username, Message: msg,
		ProposedVersion: req.ProposedVersion, BaseVersion: base, Status: domain.SubmissionPending, CreatedAt: now,
		Snapshot: domain.Snapshot{
			ID: id, ProjectID: p.ID, CreatedBy: actor.ID, MachineID: req.MachineID, ManifestHash: mhash,
			ArchiveHash: req.ArchiveHash, Size: TotalSize(req.Manifest), ArchiveSize: asize,
			FileCount: len(req.Manifest.Files), CreatedAt: now, Message: msg,
		},
	})
	if err != nil {
		return domain.Submission{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, MachineID: req.MachineID, Action: audit.ActionSubmissionCreated, Resource: "submission:" + sub.ID})
	return sub, nil
}

// ListSubmissions returns pending submissions (all of them if includeResolved).
// The creator sees everyone's; a contributor sees only their own.
func (s *Service) ListSubmissions(ctx context.Context, actor domain.User, projectRef string, includeResolved bool) ([]domain.Submission, error) {
	p, err := s.projects.Resolve(ctx, actor, projectRef, auth.ActionProjectRead)
	if err != nil {
		return nil, err
	}
	all, err := s.submissions.ListByProject(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	creator := auth.RoleOf(actor, p) == domain.RoleCreator
	out := make([]domain.Submission, 0, len(all))
	for _, sub := range all {
		if !creator && sub.Author != actor.ID {
			continue
		}
		if !includeResolved && sub.Status != domain.SubmissionPending {
			continue
		}
		out = append(out, sub)
	}
	return out, nil
}

// GetSubmission returns a submission the actor may see: the creator any, a
// contributor only their own. Anyone else gets "not found".
func (s *Service) GetSubmission(ctx context.Context, actor domain.User, id string) (domain.Submission, error) {
	sub, err := s.submissions.GetByID(ctx, id)
	if err != nil {
		return domain.Submission{}, err
	}
	p, err := s.projects.Resolve(ctx, actor, sub.ProjectID, auth.ActionProjectRead)
	if err != nil {
		return domain.Submission{}, gerr.Wrap(gerr.ErrSubmissionNotFound, "%s", id)
	}
	if auth.RoleOf(actor, p) != domain.RoleCreator && sub.Author != actor.ID {
		return domain.Submission{}, gerr.Wrap(gerr.ErrSubmissionNotFound, "%s", id)
	}
	return sub, nil
}

// DismissSubmission closes a pending submission without accepting it. The
// creator can dismiss any; a contributor can withdraw their own.
func (s *Service) DismissSubmission(ctx context.Context, actor domain.User, id string) (domain.Submission, error) {
	sub, err := s.GetSubmission(ctx, actor, id)
	if err != nil {
		return domain.Submission{}, err
	}
	if sub.Status != domain.SubmissionPending {
		return domain.Submission{}, gerr.Wrap(gerr.ErrSubmissionClosed, "contribution #%d is already %s", sub.Seq, sub.Status)
	}
	sub.Status = domain.SubmissionDismissed
	sub.ResolvedBy, sub.ResolvedByName, sub.ResolvedAt = actor.ID, actor.Username, s.now().UTC()
	if err := s.submissions.Update(ctx, sub); err != nil {
		return domain.Submission{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionSubmissionDismissed, Resource: "submission:" + sub.ID})
	return sub, nil
}
