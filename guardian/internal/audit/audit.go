// Package audit records security-sensitive operations. Entries identify who
// did what to which resource and never contain secrets.
package audit

import (
	"context"
	"log/slog"
	"time"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/ids"
	"github.com/drexx-technologies/guardian/internal/repository"
)

// Audited actions.
const (
	ActionLogin               = "login"
	ActionLogout              = "logout"
	ActionSnapshotCreated     = "snapshot_created"
	ActionSnapshotDownload    = "snapshot_downloaded"
	ActionSnapshotDeleted     = "snapshot_deleted"
	ActionProjectCreated      = "project_created"
	ActionProjectDeleted      = "project_deleted"
	ActionMachineRegistered   = "machine_registered"
	ActionUserCreated         = "user_created"
	ActionSnapshotBumped      = "snapshot_bumped"
	ActionSnapshotRestored    = "snapshot_restored"
	ActionSubmissionCreated   = "submission_created"
	ActionSubmissionApproved  = "submission_approved"
	ActionSubmissionDismissed = "submission_dismissed"
)

// Recorder records audit entries. Implementations must not fail callers.
type Recorder interface {
	Record(ctx context.Context, e domain.AuditEntry)
}

// RepoRecorder writes to a repository and logs the event.
type RepoRecorder struct {
	repo repository.AuditRepository
	log  *slog.Logger
	now  func() time.Time
}

// NewRecorder builds a RepoRecorder.
func NewRecorder(repo repository.AuditRepository, log *slog.Logger) *RepoRecorder {
	return &RepoRecorder{repo: repo, log: log, now: time.Now}
}

// Record implements Recorder. Failures are logged, never returned.
func (r *RepoRecorder) Record(ctx context.Context, e domain.AuditEntry) {
	e.ID = ids.New("aud")
	if e.At.IsZero() {
		e.At = r.now().UTC()
	}
	if err := r.repo.Append(ctx, e); err != nil {
		r.log.Error("audit write failed", "action", e.Action, "error", err.Error())
		return
	}
	r.log.Info("audit", "event", e.Action, "user", e.UserID, "machine", e.MachineID, "resource", e.Resource)
}

// Nop discards entries.
type Nop struct{}

// Record implements Recorder.
func (Nop) Record(context.Context, domain.AuditEntry) {}
