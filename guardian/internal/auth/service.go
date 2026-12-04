package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"regexp"
	"time"

	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/ids"
	"github.com/drexx-technologies/guardian/internal/repository"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
)

// SessionTTL is how long a login token stays valid.
const SessionTTL = 30 * 24 * time.Hour

var usernameRE = regexp.MustCompile(`^[A-Za-z0-9._-]{3,64}$`)

// Service handles users, login and token authentication.
type Service struct {
	users    repository.UserRepository
	sessions repository.SessionRepository
	hasher   PasswordHasher
	audit    audit.Recorder
	now      func() time.Time
	dummy    string // hash verified for unknown users to equalize timing
}

// NewService builds the authentication service.
func NewService(users repository.UserRepository, sessions repository.SessionRepository, hasher PasswordHasher, rec audit.Recorder) *Service {
	dummy, _ := hasher.Hash("guardian-timing-equalizer")
	return &Service{users: users, sessions: sessions, hasher: hasher, audit: rec, now: time.Now, dummy: dummy}
}

// CreateUser creates an account. Passwords must be at least 8 characters.
func (s *Service) CreateUser(ctx context.Context, username, password string, admin bool) (domain.User, error) {
	if !usernameRE.MatchString(username) {
		return domain.User{}, gerr.Wrap(gerr.ErrInvalidInput, "username must be 3-64 characters of letters, digits, '.', '_' or '-'")
	}
	if len(password) < 8 {
		return domain.User{}, gerr.Wrap(gerr.ErrInvalidInput, "password must be at least 8 characters")
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return domain.User{}, err
	}
	u := domain.User{ID: ids.New("usr"), Username: username, PasswordHash: hash, Admin: admin, CreatedAt: s.now().UTC()}
	if err := s.users.Create(ctx, u); err != nil {
		return domain.User{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: u.ID, Action: audit.ActionUserCreated, Resource: "user:" + u.ID})
	return u, nil
}

// Login verifies credentials and issues a token. The raw token is returned
// once; only its hash is stored.
func (s *Service) Login(ctx context.Context, username, password string) (string, domain.User, time.Time, error) {
	u, err := s.users.GetByUsername(ctx, username)
	if err != nil {
		s.hasher.Verify(s.dummy, password)
		return "", domain.User{}, time.Time{}, gerr.ErrInvalidCredentials
	}
	if !s.hasher.Verify(u.PasswordHash, password) {
		return "", domain.User{}, time.Time{}, gerr.ErrInvalidCredentials
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", domain.User{}, time.Time{}, err
	}
	token := "gdt_" + base64.RawURLEncoding.EncodeToString(raw)
	now := s.now().UTC()
	sess := domain.Session{
		ID: ids.New("ses"), UserID: u.ID, TokenHash: hashing.Bytes([]byte(token)),
		CreatedAt: now, ExpiresAt: now.Add(SessionTTL),
	}
	if err := s.sessions.Create(ctx, sess); err != nil {
		return "", domain.User{}, time.Time{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: u.ID, Action: audit.ActionLogin, Resource: "user:" + u.ID})
	return token, u, sess.ExpiresAt, nil
}

// Authenticate resolves a bearer token to its user.
func (s *Service) Authenticate(ctx context.Context, token string) (domain.User, error) {
	if token == "" {
		return domain.User{}, gerr.ErrAuthenticationRequired
	}
	sess, err := s.sessions.GetByTokenHash(ctx, hashing.Bytes([]byte(token)))
	if err != nil {
		return domain.User{}, gerr.ErrAuthenticationRequired
	}
	if !sess.ExpiresAt.After(s.now()) {
		_ = s.sessions.DeleteByTokenHash(ctx, sess.TokenHash)
		return domain.User{}, gerr.ErrAuthenticationRequired
	}
	return s.users.GetByID(ctx, sess.UserID)
}

// Logout revokes a token.
func (s *Service) Logout(ctx context.Context, actor domain.User, token string) error {
	if err := s.sessions.DeleteByTokenHash(ctx, hashing.Bytes([]byte(token))); err != nil {
		return err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionLogout, Resource: "user:" + actor.ID})
	return nil
}

// UserCount reports how many accounts exist.
func (s *Service) UserCount(ctx context.Context) (int, error) { return s.users.Count(ctx) }
