// Package projects implements project lifecycle and project resolution.
package projects

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/auth"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/ids"
	"github.com/drexx-technologies/guardian/internal/repository"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify turns a project name into a URL-safe slug.
func Slugify(name string) string {
	s := nonSlug.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
	return strings.Trim(s, "-")
}

// Service manages projects.
type Service struct {
	projects  repository.ProjectRepository
	snapshots repository.SnapshotRepository
	perms     repository.PermissionRepository
	authz     *auth.Authorizer
	audit     audit.Recorder
	now       func() time.Time
}

// NewService builds the project service.
func NewService(p repository.ProjectRepository, s repository.SnapshotRepository, perms repository.PermissionRepository, authz *auth.Authorizer, rec audit.Recorder) *Service {
	return &Service{projects: p, snapshots: s, perms: perms, authz: authz, audit: rec, now: time.Now}
}

// Create makes a project owned by actor.
func (s *Service) Create(ctx context.Context, actor domain.User, name string) (domain.Project, error) {
	name = strings.TrimSpace(name)
	slug := Slugify(name)
	if name == "" || len(name) > 64 || slug == "" {
		return domain.Project{}, gerr.Wrap(gerr.ErrInvalidInput, "project name must be 1-64 characters and contain a letter or digit")
	}
	now := s.now().UTC()
	p := domain.Project{ID: ids.New("prj"), Name: name, Slug: slug, Owner: actor.ID, CreatedAt: now, UpdatedAt: now}
	if err := s.projects.Create(ctx, p); err != nil {
		return domain.Project{}, err
	}
	if err := s.perms.Set(ctx, domain.Permission{ProjectID: p.ID, UserID: actor.ID, Role: domain.RoleOwner}); err != nil {
		_ = s.projects.Delete(ctx, p.ID)
		return domain.Project{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionProjectCreated, Resource: "project:" + p.ID})
	return p, nil
}

// List returns the projects the actor can read.
func (s *Service) List(ctx context.Context, actor domain.User) ([]domain.Project, error) {
	visible, all, err := s.authz.VisibleProjectIDs(ctx, actor)
	if err != nil {
		return nil, err
	}
	all2, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Project, 0, len(all2))
	for _, p := range all2 {
		if all || visible[p.ID] {
			out = append(out, p)
		}
	}
	return out, nil
}

// Resolve finds a project by ID or slug and checks the action. A user with
// no access at all gets ErrProjectNotFound so project existence is not leaked.
func (s *Service) Resolve(ctx context.Context, actor domain.User, ref string, action auth.Action) (domain.Project, error) {
	p, err := s.lookup(ctx, ref)
	if err != nil {
		return domain.Project{}, err
	}
	if err := s.authz.Can(ctx, actor, p.ID, auth.ActionProjectRead); err != nil {
		return domain.Project{}, gerr.Wrap(gerr.ErrProjectNotFound, "%s", ref)
	}
	if action != auth.ActionProjectRead {
		if err := s.authz.Can(ctx, actor, p.ID, action); err != nil {
			return domain.Project{}, err
		}
	}
	return p, nil
}

func (s *Service) lookup(ctx context.Context, ref string) (domain.Project, error) {
	if strings.HasPrefix(ref, "prj_") {
		return s.projects.GetByID(ctx, ref)
	}
	if p, err := s.projects.GetBySlug(ctx, strings.ToLower(ref)); err == nil {
		return p, nil
	}
	return s.projects.GetBySlug(ctx, Slugify(ref))
}

// Get returns a project the actor may read.
func (s *Service) Get(ctx context.Context, actor domain.User, ref string) (domain.Project, error) {
	return s.Resolve(ctx, actor, ref, auth.ActionProjectRead)
}

// Delete removes a project and its snapshot metadata. Stored objects stay
// until garbage collection (post v0.1) so nothing is lost by accident.
func (s *Service) Delete(ctx context.Context, actor domain.User, ref string) error {
	p, err := s.Resolve(ctx, actor, ref, auth.ActionProjectDelete)
	if err != nil {
		return err
	}
	if err := s.snapshots.DeleteByProject(ctx, p.ID); err != nil {
		return err
	}
	if err := s.perms.DeleteByProject(ctx, p.ID); err != nil {
		return err
	}
	if err := s.projects.Delete(ctx, p.ID); err != nil {
		return err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionProjectDeleted, Resource: "project:" + p.ID})
	return nil
}
