package jsonstore

import (
	"context"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

type projectRepo struct{ c *collection[projectRecord] }

func newProjectRepo(path string) (*projectRepo, error) {
	c, err := openCollection[projectRecord](path)
	return &projectRepo{c: c}, err
}

func (r *projectRepo) Create(_ context.Context, p domain.Project) error {
	return r.c.write(func(m map[string]projectRecord) error {
		for _, existing := range m {
			if existing.Slug == p.Slug {
				return gerr.Wrap(gerr.ErrProjectExists, "%q", p.Slug)
			}
		}
		m[p.ID] = toProjectRecord(p)
		return nil
	})
}

func (r *projectRepo) GetByID(_ context.Context, id string) (domain.Project, error) {
	rec, ok := r.c.get(id)
	if !ok {
		return domain.Project{}, gerr.Wrap(gerr.ErrProjectNotFound, "%s", id)
	}
	return rec.domain(), nil
}

func (r *projectRepo) GetBySlug(_ context.Context, slug string) (domain.Project, error) {
	for _, rec := range r.c.list() {
		if rec.Slug == slug {
			return rec.domain(), nil
		}
	}
	return domain.Project{}, gerr.Wrap(gerr.ErrProjectNotFound, "%s", slug)
}

func (r *projectRepo) List(_ context.Context) ([]domain.Project, error) {
	recs := r.c.list()
	out := make([]domain.Project, 0, len(recs))
	for _, rec := range recs {
		out = append(out, rec.domain())
	}
	return out, nil
}

func (r *projectRepo) Delete(_ context.Context, id string) error {
	return r.c.write(func(m map[string]projectRecord) error {
		if _, ok := m[id]; !ok {
			return gerr.Wrap(gerr.ErrProjectNotFound, "%s", id)
		}
		delete(m, id)
		return nil
	})
}
