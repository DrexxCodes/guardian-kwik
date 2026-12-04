package jsonstore

import (
	"context"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

type userRepo struct{ c *collection[userRecord] }

func newUserRepo(path string) (*userRepo, error) {
	c, err := openCollection[userRecord](path)
	return &userRepo{c: c}, err
}

func (r *userRepo) Create(_ context.Context, u domain.User) error {
	return r.c.write(func(m map[string]userRecord) error {
		for _, existing := range m {
			if existing.Username == u.Username {
				return gerr.Wrap(gerr.ErrUserExists, "%q", u.Username)
			}
		}
		m[u.ID] = toUserRecord(u)
		return nil
	})
}

func (r *userRepo) GetByID(_ context.Context, id string) (domain.User, error) {
	rec, ok := r.c.get(id)
	if !ok {
		return domain.User{}, gerr.ErrAuthenticationRequired
	}
	return rec.domain(), nil
}

func (r *userRepo) GetByUsername(_ context.Context, username string) (domain.User, error) {
	for _, rec := range r.c.list() {
		if rec.Username == username {
			return rec.domain(), nil
		}
	}
	return domain.User{}, gerr.ErrInvalidCredentials
}

func (r *userRepo) Count(_ context.Context) (int, error) { return len(r.c.list()), nil }

type sessionRepo struct{ c *collection[sessionRecord] }

func newSessionRepo(path string) (*sessionRepo, error) {
	c, err := openCollection[sessionRecord](path)
	return &sessionRepo{c: c}, err
}

func (r *sessionRepo) Create(_ context.Context, s domain.Session) error {
	return r.c.write(func(m map[string]sessionRecord) error {
		m[s.ID] = sessionRecord{ID: s.ID, UserID: s.UserID, TokenHash: s.TokenHash, CreatedAt: s.CreatedAt, ExpiresAt: s.ExpiresAt}
		return nil
	})
}

func (r *sessionRepo) GetByTokenHash(_ context.Context, hash string) (domain.Session, error) {
	for _, rec := range r.c.list() {
		if rec.TokenHash == hash {
			return rec.domain(), nil
		}
	}
	return domain.Session{}, gerr.ErrAuthenticationRequired
}

func (r *sessionRepo) DeleteByTokenHash(_ context.Context, hash string) error {
	return r.c.write(func(m map[string]sessionRecord) error {
		for id, rec := range m {
			if rec.TokenHash == hash {
				delete(m, id)
			}
		}
		return nil
	})
}
