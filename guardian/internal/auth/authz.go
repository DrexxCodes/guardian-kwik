package auth

import (
	"context"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/repository"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Action is something a user may be allowed to do on a project.
type Action string

// Project actions.
const (
	ActionProjectRead   Action = "project.read"
	ActionProjectDelete Action = "project.delete"
	ActionSnapshotRead  Action = "snapshot.read"
	// ActionSnapshotSubmit hands a snapshot to the creator for review.
	ActionSnapshotSubmit Action = "snapshot.submit"
	// ActionSnapshotPush publishes a snapshot as a version straight away.
	ActionSnapshotPush   Action = "snapshot.push"
	ActionSnapshotDelete Action = "snapshot.delete"
	// ActionSubmissionReview covers seeing every contributor's submission,
	// approving and dismissing them.
	ActionSubmissionReview Action = "submission.review"
	// ActionBumpedManage lists and restores versions replaced by --force.
	ActionBumpedManage Action = "bumped.manage"
)

// There are exactly two roles. Everyone who can sign in is a contributor on
// every project; the creator is the user who made the project.
var rolePermissions = map[domain.Role]map[Action]bool{
	domain.RoleCreator: {
		ActionProjectRead: true, ActionProjectDelete: true,
		ActionSnapshotRead: true, ActionSnapshotSubmit: true, ActionSnapshotPush: true, ActionSnapshotDelete: true,
		ActionSubmissionReview: true, ActionBumpedManage: true,
	},
	domain.RoleContributor: {
		ActionProjectRead: true, ActionSnapshotRead: true, ActionSnapshotSubmit: true,
	},
}

// RoleOf returns the user's role on a project: a server admin or the
// project's creator is a creator, everyone else a contributor.
func RoleOf(user domain.User, p domain.Project) domain.Role {
	if user.Admin || (p.Owner != "" && p.Owner == user.ID) {
		return domain.RoleCreator
	}
	return domain.RoleContributor
}

// Authorizer answers "may this user do this action on this project?".
// Handlers and services call it; they never inspect roles themselves.
type Authorizer struct {
	projects repository.ProjectRepository
}

// NewAuthorizer builds an Authorizer.
func NewAuthorizer(projects repository.ProjectRepository) *Authorizer {
	return &Authorizer{projects: projects}
}

// RoleFor returns the user's role on a project. Server admins are operators
// and count as creators everywhere.
func (a *Authorizer) RoleFor(ctx context.Context, user domain.User, projectID string) (domain.Role, error) {
	if user.Admin {
		return domain.RoleCreator, nil
	}
	p, err := a.projects.GetByID(ctx, projectID)
	if err != nil {
		return "", err
	}
	return RoleOf(user, p), nil
}

// Can returns nil if user may perform action on the project, otherwise
// ErrPermissionDenied.
func (a *Authorizer) Can(ctx context.Context, user domain.User, projectID string, action Action) error {
	role, err := a.RoleFor(ctx, user, projectID)
	if err != nil {
		return err
	}
	if !rolePermissions[role][action] {
		return gerr.Wrap(gerr.ErrPermissionDenied, "%s", action)
	}
	return nil
}

// CanAny returns nil if the user may perform action on at least one project.
// It guards project-independent endpoints such as object upload. Because
// every signed-in user is at least a contributor, contributor actions pass
// for everyone.
func (a *Authorizer) CanAny(ctx context.Context, user domain.User, action Action) error {
	if user.Admin || rolePermissions[domain.RoleContributor][action] {
		return nil
	}
	all, err := a.projects.List(ctx)
	if err != nil {
		return err
	}
	for _, p := range all {
		if RoleOf(user, p) == domain.RoleCreator && rolePermissions[domain.RoleCreator][action] {
			return nil
		}
	}
	return gerr.Wrap(gerr.ErrPermissionDenied, "%s", action)
}
