package jsonstore

import (
	"context"
	"sort"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

type snapshotRepo struct{ c *collection[snapshotRecord] }

func newSnapshotRepo(path string) (*snapshotRepo, error) {
	c, err := openCollection[snapshotRecord](path)
	return &snapshotRepo{c: c}, err
}

func (r *snapshotRepo) Create(_ context.Context, s domain.Snapshot) error {
	return r.c.write(func(m map[string]snapshotRecord) error {
		for _, existing := range m {
			if existing.ProjectID == s.ProjectID && existing.Version == s.Version {
				return gerr.Wrap(gerr.ErrVersionExists, "%q", s.Version)
			}
		}
		m[s.ID] = toSnapshotRecord(s)
		return nil
	})
}

func (r *snapshotRepo) GetByID(_ context.Context, id string) (domain.Snapshot, error) {
	rec, ok := r.c.get(id)
	if !ok {
		return domain.Snapshot{}, gerr.Wrap(gerr.ErrSnapshotNotFound, "%s", id)
	}
	return rec.domain(), nil
}

func (r *snapshotRepo) GetByVersion(_ context.Context, projectID, version string) (domain.Snapshot, error) {
	for _, rec := range r.c.list() {
		if rec.ProjectID == projectID && rec.Version == version {
			return rec.domain(), nil
		}
	}
	return domain.Snapshot{}, gerr.Wrap(gerr.ErrSnapshotNotFound, "version %q", version)
}

func (r *snapshotRepo) ListByProject(_ context.Context, projectID string) ([]domain.Snapshot, error) {
	var out []domain.Snapshot
	for _, rec := range r.c.list() {
		if rec.ProjectID == projectID {
			out = append(out, rec.domain())
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *snapshotRepo) Delete(_ context.Context, id string) error {
	return r.c.write(func(m map[string]snapshotRecord) error {
		if _, ok := m[id]; !ok {
			return gerr.Wrap(gerr.ErrSnapshotNotFound, "%s", id)
		}
		delete(m, id)
		return nil
	})
}

func (r *snapshotRepo) DeleteByProject(_ context.Context, projectID string) error {
	return r.c.write(func(m map[string]snapshotRecord) error {
		for id, rec := range m {
			if rec.ProjectID == projectID {
				delete(m, id)
			}
		}
		return nil
	})
}
