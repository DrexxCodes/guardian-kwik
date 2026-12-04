// Package machines registers developer machines. Only operational facts
// (name, hostname, OS, architecture, version) are stored.
package machines

import (
	"context"
	"strings"
	"time"

	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/repository"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Service manages machine registration.
type Service struct {
	repo  repository.MachineRepository
	audit audit.Recorder
	now   func() time.Time
}

// NewService builds the machine service.
func NewService(repo repository.MachineRepository, rec audit.Recorder) *Service {
	return &Service{repo: repo, audit: rec, now: time.Now}
}

// Register records or refreshes the caller's machine.
func (s *Service) Register(ctx context.Context, actor domain.User, m domain.Machine) (domain.Machine, error) {
	m.Name = strings.TrimSpace(m.Name)
	m.Hostname = strings.TrimSpace(m.Hostname)
	if m.Name == "" || len(m.Name) > 128 || len(m.Hostname) > 255 {
		return domain.Machine{}, gerr.Wrap(gerr.ErrInvalidInput, "machine name is required (max 128 characters)")
	}
	now := s.now().UTC()
	m.UserID, m.LastSeen, m.CreatedAt = actor.ID, now, now
	stored, err := s.repo.Upsert(ctx, m)
	if err != nil {
		return domain.Machine{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, MachineID: stored.ID, Action: audit.ActionMachineRegistered, Resource: "machine:" + stored.ID})
	return stored, nil
}

// List returns the caller's machines.
func (s *Service) List(ctx context.Context, actor domain.User) ([]domain.Machine, error) {
	return s.repo.ListByUser(ctx, actor.ID)
}
