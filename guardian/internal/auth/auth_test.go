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
	return svc, NewAuthorizer(store.Projects()), store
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
	if err := store.Projects().Create(ctx, domain.Project{ID: "p1", Name: "p1", Slug: "p1", Owner: "alice"}); err != nil {
		t.Fatal(err)
	}
	creator := domain.User{ID: "alice"}
	contributor := domain.User{ID: "bob"} // never granted anything: everyone is a contributor
	expect := map[string]map[Action]bool{
		"creator": {
			ActionProjectRead: true, ActionProjectDelete: true, ActionSnapshotRead: true, ActionSnapshotSubmit: true,
			ActionSnapshotPush: true, ActionSnapshotDelete: true, ActionSubmissionReview: true, ActionBumpedManage: true,
		},
		"contributor": {
			ActionProjectRead: true, ActionProjectDelete: false, ActionSnapshotRead: true, ActionSnapshotSubmit: true,
			ActionSnapshotPush: false, ActionSnapshotDelete: false, ActionSubmissionReview: false, ActionBumpedManage: false,
		},
	}
	for name, u := range map[string]domain.User{"creator": creator, "contributor": contributor} {
		for action, allowed := range expect[name] {
			err := authz.Can(ctx, u, "p1", action)
			if allowed && err != nil {
				t.Errorf("%s should %s: %v", name, action, err)
			}
			if !allowed && !errors.Is(err, gerr.ErrPermissionDenied) {
				t.Errorf("%s must not %s: %v", name, action, err)
			}
		}
	}
	if r, _ := authz.RoleFor(ctx, creator, "p1"); r != domain.RoleCreator {
		t.Errorf("owner role = %q", r)
	}
	if r, _ := authz.RoleFor(ctx, contributor, "p1"); r != domain.RoleContributor {
		t.Errorf("other role = %q", r)
	}
	if err := authz.Can(ctx, contributor, "missing", ActionProjectRead); !errors.Is(err, gerr.ErrProjectNotFound) {
		t.Errorf("unknown project: %v", err)
	}
}

func TestServerAdminActsAsCreatorEverywhere(t *testing.T) {
	_, authz, store := newService(t)
	ctx := context.Background()
	store.Projects().Create(ctx, domain.Project{ID: "p1", Name: "p1", Slug: "p1", Owner: "alice"})
	admin := domain.User{ID: "root", Admin: true}
	for _, a := range []Action{ActionProjectDelete, ActionSnapshotPush, ActionSubmissionReview, ActionBumpedManage} {
		if err := authz.Can(ctx, admin, "p1", a); err != nil {
			t.Errorf("server admin must %s: %v", a, err)
		}
	}
}

func TestCanAnyIsOpenToEverySignedInUserForContributorActions(t *testing.T) {
	_, authz, store := newService(t)
	ctx := context.Background()
	stranger := domain.User{ID: "stranger"}
	for _, a := range []Action{ActionSnapshotRead, ActionSnapshotSubmit} {
		if err := authz.CanAny(ctx, stranger, a); err != nil {
			t.Errorf("everyone is a contributor, %s: %v", a, err)
		}
	}
	// creator-only actions need to own a project somewhere
	if err := authz.CanAny(ctx, stranger, ActionSnapshotPush); !errors.Is(err, gerr.ErrPermissionDenied) {
		t.Errorf("stranger CanAny push: %v", err)
	}
	store.Projects().Create(ctx, domain.Project{ID: "p2", Name: "p2", Slug: "p2", Owner: "stranger"})
	if err := authz.CanAny(ctx, stranger, ActionSnapshotPush); err != nil {
		t.Errorf("owner CanAny push: %v", err)
	}
}

func TestRoleOfAndLabels(t *testing.T) {
	p := domain.Project{Owner: "alice"}
	if RoleOf(domain.User{ID: "alice"}, p) != domain.RoleCreator || RoleOf(domain.User{ID: "bob"}, p) != domain.RoleContributor {
		t.Fatal("creator is the owner, everyone else a contributor")
	}
	if RoleOf(domain.User{ID: "x", Admin: true}, p) != domain.RoleCreator {
		t.Fatal("server admin acts as creator")
	}
	if domain.RoleCreator != "ctor" || domain.RoleContributor != "ctbr" || domain.RoleCreator.Label() != "creator" || domain.RoleContributor.Label() != "contributor" {
		t.Fatal("role names changed")
	}
}
