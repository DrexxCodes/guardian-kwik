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
	ActionProjectRead    Action = "project.read"
	ActionProjectDelete  Action = "project.delete"
	ActionSnapshotRead   Action = "snapshot.read"
	ActionSnapshotPush   Action = "snapshot.push"
	ActionSnapshotDelete Action = "snapshot.delete"
)

var rolePermissions = map[domain.Role]map[Action]bool{
	domain.RoleOwner: {
		ActionProjectRead: true, ActionProjectDelete: true,
		ActionSnapshotRead: true, ActionSnapshotPush: true, ActionSnapshotDelete: true,
	},
	domain.RoleAdmin: {
		ActionProjectRead:  true,
		ActionSnapshotRead: true, ActionSnapshotPush: true, ActionSnapshotDelete: true,
	},
	domain.RoleDeveloper: {
		ActionProjectRead: true, ActionSnapshotRead: true, ActionSnapshotPush: true,
	},
	domain.RoleViewer: {
		ActionProjectRead: true, ActionSnapshotRead: true,
	},
}

// Authorizer answers "may this user do this action on this project?".
// Handlers and services call it; they never inspect roles themselves.
type Authorizer struct {
	perms repository.PermissionRepository
}

// NewAuthorizer builds an Authorizer.
func NewAuthorizer(perms repository.PermissionRepository) *Authorizer {
	return &Authorizer{perms: perms}
}

// RoleFor returns the user's role on a project. Server admins count as owners.
func (a *Authorizer) RoleFor(ctx context.Context, user domain.User, projectID string) (domain.Role, bool, error) {
	if user.Admin {
		return domain.RoleOwner, true, nil
	}
	return a.perms.Get(ctx, projectID, user.ID)
}

// Can returns nil if user may perform action on the project, otherwise
// ErrPermissionDenied.
func (a *Authorizer) Can(ctx context.Context, user domain.User, projectID string, action Action) error {
	role, ok, err := a.RoleFor(ctx, user, projectID)
	if err != nil {
		return err
	}
	if !ok || !rolePermissions[role][action] {
		return gerr.Wrap(gerr.ErrPermissionDenied, "%s", action)
	}
	return nil
}

// CanAny returns nil if the user may perform action on at least one project
// (or is a server admin). It guards project-independent endpoints such as
// object upload.
func (a *Authorizer) CanAny(ctx context.Context, user domain.User, action Action) error {
	if user.Admin {
		return nil
	}
	perms, err := a.perms.ListByUser(ctx, user.ID)
	if err != nil {
		return err
	}
	for _, p := range perms {
		if rolePermissions[p.Role][action] {
			return nil
		}
	}
	return gerr.Wrap(gerr.ErrPermissionDenied, "%s", action)
}

// VisibleProjectIDs returns the project IDs the user can read. all is true
// for server admins.
func (a *Authorizer) VisibleProjectIDs(ctx context.Context, user domain.User) (ids map[string]bool, all bool, err error) {
	if user.Admin {
		return nil, true, nil
	}
	perms, err := a.perms.ListByUser(ctx, user.ID)
	if err != nil {
		return nil, false, err
	}
	ids = make(map[string]bool, len(perms))
	for _, p := range perms {
		if rolePermissions[p.Role][ActionProjectRead] {
			ids[p.ProjectID] = true
		}
	}
	return ids, false, nil
}
