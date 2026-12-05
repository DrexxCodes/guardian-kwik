package jsonstore

import (
	"context"
	"sort"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Submissions and bumped entries live in their own files so that
// snapshots.json stays append-only and immutable: a snapshot never changes
// state, these records do.

type submissionRepo struct{ c *collection[submissionRecord] }

func newSubmissionRepo(path string) (*submissionRepo, error) {
	c, err := openCollection[submissionRecord](path)
	return &submissionRepo{c: c}, err
}

func (r *submissionRepo) Create(_ context.Context, s domain.Submission) (domain.Submission, error) {
	err := r.c.write(func(m map[string]submissionRecord) error {
		max := 0
		for _, rec := range m {
			if rec.ProjectID == s.ProjectID && rec.Seq > max {
				max = rec.Seq
			}
		}
		s.Seq = max + 1
		m[s.ID] = toSubmissionRecord(s)
		return nil
	})
	return s, err
}

func (r *submissionRepo) GetByID(_ context.Context, id string) (domain.Submission, error) {
	rec, ok := r.c.get(id)
	if !ok {
		return domain.Submission{}, gerr.Wrap(gerr.ErrSubmissionNotFound, "%s", id)
	}
	return rec.domain(), nil
}

func (r *submissionRepo) ListByProject(_ context.Context, projectID string) ([]domain.Submission, error) {
	var out []domain.Submission
	for _, rec := range r.c.list() {
		if rec.ProjectID == projectID {
			out = append(out, rec.domain())
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out, nil
}

func (r *submissionRepo) Update(_ context.Context, s domain.Submission) error {
	return r.c.write(func(m map[string]submissionRecord) error {
		if _, ok := m[s.ID]; !ok {
			return gerr.Wrap(gerr.ErrSubmissionNotFound, "%s", s.ID)
		}
		m[s.ID] = toSubmissionRecord(s)
		return nil
	})
}

func (r *submissionRepo) DeleteByProject(_ context.Context, projectID string) error {
	return r.c.write(func(m map[string]submissionRecord) error {
		for id, rec := range m {
			if rec.ProjectID == projectID {
				delete(m, id)
			}
		}
		return nil
	})
}

type bumpedRepo struct{ c *collection[bumpedRecord] }

func newBumpedRepo(path string) (*bumpedRepo, error) {
	c, err := openCollection[bumpedRecord](path)
	return &bumpedRepo{c: c}, err
}

func (r *bumpedRepo) Create(_ context.Context, b domain.Bumped) (domain.Bumped, error) {
	err := r.c.write(func(m map[string]bumpedRecord) error {
		max := 0
		for _, rec := range m {
			if rec.ProjectID == b.ProjectID && rec.Seq > max {
				max = rec.Seq
			}
		}
		b.Seq = max + 1
		m[b.ID] = toBumpedRecord(b)
		return nil
	})
	return b, err
}

func (r *bumpedRepo) GetByID(_ context.Context, id string) (domain.Bumped, error) {
	rec, ok := r.c.get(id)
	if !ok {
		return domain.Bumped{}, gerr.Wrap(gerr.ErrBumpedNotFound, "%s", id)
	}
	return rec.domain(), nil
}

func (r *bumpedRepo) ListByProject(_ context.Context, projectID string) ([]domain.Bumped, error) {
	var out []domain.Bumped
	for _, rec := range r.c.list() {
		if rec.ProjectID == projectID {
			out = append(out, rec.domain())
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out, nil
}

func (r *bumpedRepo) Update(_ context.Context, b domain.Bumped) error {
	return r.c.write(func(m map[string]bumpedRecord) error {
		if _, ok := m[b.ID]; !ok {
			return gerr.Wrap(gerr.ErrBumpedNotFound, "%s", b.ID)
		}
		m[b.ID] = toBumpedRecord(b)
		return nil
	})
}

func (r *bumpedRepo) Delete(_ context.Context, id string) error {
	return r.c.write(func(m map[string]bumpedRecord) error {
		if _, ok := m[id]; !ok {
			return gerr.Wrap(gerr.ErrBumpedNotFound, "%s", id)
		}
		delete(m, id)
		return nil
	})
}

func (r *bumpedRepo) DeleteByProject(_ context.Context, projectID string) error {
	return r.c.write(func(m map[string]bumpedRecord) error {
		for id, rec := range m {
			if rec.ProjectID == projectID {
				delete(m, id)
			}
		}
		return nil
	})
}
