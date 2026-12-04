package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/repository/jsonstore"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func newService(t *testing.T) (*Service, *Authorizer, *jsonstore.Store) {
	t.Helper()
	store, err := jsonstore.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(store.Users(), store.Sessions(), NewPBKDF2Hasher(1000), audit.Nop{})
	return svc, NewAuthorizer(store.Permissions()), store
}

func TestPasswordHashing(t *testing.T) {
	h := NewPBKDF2Hasher(1000)
	hash, err := h.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "correct horse" {
		t.Fatal("password stored in plaintext")
	}
	if !h.Verify(hash, "correct horse") || h.Verify(hash, "wrong") || h.Verify("garbage", "x") {
		t.Fatal("verify misbehaves")
	}
	hash2, _ := h.Hash("correct horse")
	if hash == hash2 {
		t.Fatal("salts must differ")
	}
}

func TestLoginAuthenticateLogout(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	if _, err := svc.CreateUser(ctx, "jerry", "password123", false); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := svc.Login(ctx, "jerry", "bad"); !errors.Is(err, gerr.ErrInvalidCredentials) {
		t.Fatalf("bad password: %v", err)
	}
	if _, _, _, err := svc.Login(ctx, "ghost", "password123"); !errors.Is(err, gerr.ErrInvalidCredentials) {
		t.Fatalf("unknown user must look the same: %v", err)
	}
	token, user, _, err := svc.Login(ctx, "jerry", "password123")
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Authenticate(ctx, token)
	if err != nil || got.ID != user.ID {
		t.Fatalf("authenticate: %v %v", got, err)
	}
	if _, err := svc.Authenticate(ctx, token+"x"); !errors.Is(err, gerr.ErrAuthenticationRequired) {
		t.Fatalf("forged token accepted: %v", err)
	}
	if err := svc.Logout(ctx, user, token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, gerr.ErrAuthenticationRequired) {
		t.Fatalf("token still valid after logout: %v", err)
	}
}

func TestSessionStoresOnlyTokenHash(t *testing.T) {
	svc, _, store := newService(t)
	ctx := context.Background()
	svc.CreateUser(ctx, "jerry", "password123", false)
	token, _, _, _ := svc.Login(ctx, "jerry", "password123")
	if _, err := store.Sessions().GetByTokenHash(ctx, token); err == nil {
		t.Fatal("raw token must not be a lookup key")
	}
}

func TestCreateUserValidation(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	if _, err := svc.CreateUser(ctx, "x", "password123", false); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("short username: %v", err)
	}
	if _, err := svc.CreateUser(ctx, "valid.name", "short", false); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("short password: %v", err)
	}
	svc.CreateUser(ctx, "dup-user", "password123", false)
	if _, err := svc.CreateUser(ctx, "dup-user", "password123", false); !errors.Is(err, gerr.ErrUserExists) {
		t.Fatalf("duplicate: %v", err)
	}
}

func TestAuthorizationMatrix(t *testing.T) {
	_, authz, store := newService(t)
	ctx := context.Background()
	roles := map[domain.Role]map[Action]bool{
		domain.RoleOwner:     {ActionProjectRead: true, ActionProjectDelete: true, ActionSnapshotRead: true, ActionSnapshotPush: true, ActionSnapshotDelete: true},
		domain.RoleAdmin:     {ActionProjectRead: true, ActionProjectDelete: false, ActionSnapshotRead: true, ActionSnapshotPush: true, ActionSnapshotDelete: true},
		domain.RoleDeveloper: {ActionProjectRead: true, ActionProjectDelete: false, ActionSnapshotRead: true, ActionSnapshotPush: true, ActionSnapshotDelete: false},
		domain.RoleViewer:    {ActionProjectRead: true, ActionProjectDelete: false, ActionSnapshotRead: true, ActionSnapshotPush: false, ActionSnapshotDelete: false},
	}
	for role, expect := range roles {
		u := domain.User{ID: "u-" + string(role)}
		store.Permissions().Set(ctx, domain.Permission{ProjectID: "p1", UserID: u.ID, Role: role})
		for action, allowed := range expect {
			err := authz.Can(ctx, u, "p1", action)
			if allowed && err != nil {
				t.Errorf("%s should %s: %v", role, action, err)
			}
			if !allowed && !errors.Is(err, gerr.ErrPermissionDenied) {
				t.Errorf("%s must not %s: %v", role, action, err)
			}
		}
	}
}

func TestNoRoleMeansDeniedAndServerAdminAllowed(t *testing.T) {
	_, authz, _ := newService(t)
	ctx := context.Background()
	stranger := domain.User{ID: "stranger"}
	if err := authz.Can(ctx, stranger, "p1", ActionProjectRead); !errors.Is(err, gerr.ErrPermissionDenied) {
		t.Fatalf("stranger: %v", err)
	}
	if err := authz.CanAny(ctx, stranger, ActionSnapshotPush); !errors.Is(err, gerr.ErrPermissionDenied) {
		t.Fatalf("stranger CanAny: %v", err)
	}
	admin := domain.User{ID: "root", Admin: true}
	if err := authz.Can(ctx, admin, "any", ActionProjectDelete); err != nil {
		t.Fatalf("server admin: %v", err)
	}
	if err := authz.CanAny(ctx, admin, ActionSnapshotPush); err != nil {
		t.Fatalf("server admin CanAny: %v", err)
	}
}
