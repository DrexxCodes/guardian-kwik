package jsonstore

import (
	"os"
	"path/filepath"

	"github.com/drexx-technologies/guardian/internal/repository"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Store bundles every repository backed by JSON files in one directory.
type Store struct {
	projects    *projectRepo
	snapshots   *snapshotRepo
	users       *userRepo
	sessions    *sessionRepo
	submissions *submissionRepo
	bumped      *bumpedRepo
	machines    *machineRepo
	audit       *auditRepo
}

// Open opens (creating if needed) the metadata directory.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, gerr.Wrap(gerr.ErrStorageUnavailable, "%v", err)
	}
	s := &Store{}
	var err error
	if s.projects, err = newProjectRepo(filepath.Join(dir, "projects.json")); err != nil {
		return nil, err
	}
	if s.snapshots, err = newSnapshotRepo(filepath.Join(dir, "snapshots.json")); err != nil {
		return nil, err
	}
	if s.users, err = newUserRepo(filepath.Join(dir, "users.json")); err != nil {
		return nil, err
	}
	if s.sessions, err = newSessionRepo(filepath.Join(dir, "sessions.json")); err != nil {
		return nil, err
	}
	if s.submissions, err = newSubmissionRepo(filepath.Join(dir, "submissions.json")); err != nil {
		return nil, err
	}
	if s.bumped, err = newBumpedRepo(filepath.Join(dir, "bumped.json")); err != nil {
		return nil, err
	}
	if s.machines, err = newMachineRepo(filepath.Join(dir, "machines.json")); err != nil {
		return nil, err
	}
	if s.audit, err = newAuditRepo(filepath.Join(dir, "audit_logs.json")); err != nil {
		return nil, err
	}
	return s, nil
}

// Projects returns the project repository.
func (s *Store) Projects() repository.ProjectRepository { return s.projects }

// Snapshots returns the snapshot repository.
func (s *Store) Snapshots() repository.SnapshotRepository { return s.snapshots }

// Users returns the user repository.
func (s *Store) Users() repository.UserRepository { return s.users }

// Sessions returns the session repository.
func (s *Store) Sessions() repository.SessionRepository { return s.sessions }

// Submissions returns the contributor submission repository.
func (s *Store) Submissions() repository.SubmissionRepository { return s.submissions }

// Bumped returns the repository of versions replaced by forced pushes.
func (s *Store) Bumped() repository.BumpedRepository { return s.bumped }

// Machines returns the machine repository.
func (s *Store) Machines() repository.MachineRepository { return s.machines }

// Audit returns the audit repository.
func (s *Store) Audit() repository.AuditRepository { return s.audit }
