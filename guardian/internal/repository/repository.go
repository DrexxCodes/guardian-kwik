// Package repository defines the data-access interfaces Guardian's services
// depend on. PocketBase, the JSON file store and any future database are
// implementations behind these interfaces.
//
// SnapshotRepository intentionally has no update method: snapshots are
// immutable, and that is enforced by the type system.
package repository

import (
	"context"

	"github.com/drexx-technologies/guardian/internal/domain"
)

// ProjectRepository persists projects.
type ProjectRepository interface {
	// Create fails with ErrProjectExists if the slug is taken.
	Create(ctx context.Context, p domain.Project) error
	GetByID(ctx context.Context, id string) (domain.Project, error)
	GetBySlug(ctx context.Context, slug string) (domain.Project, error)
	List(ctx context.Context) ([]domain.Project, error)
	Delete(ctx context.Context, id string) error
}

// SnapshotRepository persists immutable snapshots.
type SnapshotRepository interface {
	// Create fails with ErrVersionExists if the version is taken in the project.
	Create(ctx context.Context, s domain.Snapshot) error
	GetByID(ctx context.Context, id string) (domain.Snapshot, error)
	GetByVersion(ctx context.Context, projectID, version string) (domain.Snapshot, error)
	// ListByProject returns snapshots newest first.
	ListByProject(ctx context.Context, projectID string) ([]domain.Snapshot, error)
	Delete(ctx context.Context, id string) error
	DeleteByProject(ctx context.Context, projectID string) error
}

// UserRepository persists users.
type UserRepository interface {
	// Create fails with ErrUserExists if the username is taken.
	Create(ctx context.Context, u domain.User) error
	GetByID(ctx context.Context, id string) (domain.User, error)
	// GetByUsername fails with ErrInvalidCredentials when absent.
	GetByUsername(ctx context.Context, username string) (domain.User, error)
	Count(ctx context.Context) (int, error)
}

// SessionRepository persists session token hashes.
type SessionRepository interface {
	Create(ctx context.Context, s domain.Session) error
	// GetByTokenHash fails with ErrAuthenticationRequired when absent.
	GetByTokenHash(ctx context.Context, hash string) (domain.Session, error)
	DeleteByTokenHash(ctx context.Context, hash string) error
}

// SubmissionRepository persists contributor submissions. Unlike snapshots
// they change state (pending, approved, dismissed), so Update exists here.
type SubmissionRepository interface {
	// Create stores s and assigns the next per-project Seq.
	Create(ctx context.Context, s domain.Submission) (domain.Submission, error)
	// GetByID fails with ErrSubmissionNotFound when absent.
	GetByID(ctx context.Context, id string) (domain.Submission, error)
	// ListByProject returns submissions oldest first.
	ListByProject(ctx context.Context, projectID string) ([]domain.Submission, error)
	Update(ctx context.Context, s domain.Submission) error
	DeleteByProject(ctx context.Context, projectID string) error
}

// BumpedRepository persists versions replaced by a forced push.
type BumpedRepository interface {
	// Create stores b and assigns the next per-project Seq.
	Create(ctx context.Context, b domain.Bumped) (domain.Bumped, error)
	// GetByID fails with ErrBumpedNotFound when absent.
	GetByID(ctx context.Context, id string) (domain.Bumped, error)
	// ListByProject returns entries oldest first.
	ListByProject(ctx context.Context, projectID string) ([]domain.Bumped, error)
	Update(ctx context.Context, b domain.Bumped) error
	Delete(ctx context.Context, id string) error
	DeleteByProject(ctx context.Context, projectID string) error
}

// MachineRepository persists registered machines.
type MachineRepository interface {
	// Upsert registers a machine, or refreshes it if the same user already
	// registered the same name and hostname. It returns the stored machine.
	Upsert(ctx context.Context, m domain.Machine) (domain.Machine, error)
	ListByUser(ctx context.Context, userID string) ([]domain.Machine, error)
}

// AuditRepository persists audit entries (append only).
type AuditRepository interface {
	Append(ctx context.Context, e domain.AuditEntry) error
}
