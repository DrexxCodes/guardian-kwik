package snapshots

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/auth"
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// ListBumped returns the versions that forced pushes replaced, oldest first.
// Restored ones are left out unless all is set. Creator only.
func (s *Service) ListBumped(ctx context.Context, actor domain.User, projectRef string, all bool) ([]domain.Bumped, error) {
	p, err := s.projects.Resolve(ctx, actor, projectRef, auth.ActionBumpedManage)
	if err != nil {
		return nil, err
	}
	list, err := s.bumped.ListByProject(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Bumped, 0, len(list))
	for _, b := range list {
		if all || !b.Restored {
			out = append(out, b)
		}
	}
	return out, nil
}

// findBumped resolves a reference: the list number ("3", "b3" or "#3"), the
// full bmp_ id, or a version name (the most recent unrestored bump of it).
func (s *Service) findBumped(ctx context.Context, projectID, ref string) (domain.Bumped, error) {
	list, err := s.bumped.ListByProject(ctx, projectID)
	if err != nil {
		return domain.Bumped{}, err
	}
	ref = strings.TrimSpace(ref)
	if n, err := strconv.Atoi(strings.TrimLeft(strings.ToLower(ref), "b#")); err == nil && n > 0 {
		for _, b := range list {
			if b.Seq == n {
				return b, nil
			}
		}
		return domain.Bumped{}, gerr.Wrap(gerr.ErrBumpedNotFound, "no bumped version number %d", n)
	}
	for i := len(list) - 1; i >= 0; i-- {
		b := list[i]
		if b.ID == ref || (!b.Restored && b.Snapshot.Version == ref) {
			return b, nil
		}
	}
	return domain.Bumped{}, gerr.Wrap(gerr.ErrBumpedNotFound, "%s", ref)
}

// RestoreBumped brings a bumped version back as a normal version. With an
// explicit version name that name must be free. Without one it returns under
// its old name if that is free, otherwise under the first free -a, -b, ...
// suffix. The snapshot keeps its identity (id and hashes); only its name differs.
func (s *Service) RestoreBumped(ctx context.Context, actor domain.User, projectRef, ref, version string) (domain.Snapshot, domain.Bumped, error) {
	p, err := s.projects.Resolve(ctx, actor, projectRef, auth.ActionBumpedManage)
	if err != nil {
		return domain.Snapshot{}, domain.Bumped{}, err
	}
	b, err := s.findBumped(ctx, p.ID, ref)
	if err != nil {
		return domain.Snapshot{}, domain.Bumped{}, err
	}
	if b.Restored {
		return domain.Snapshot{}, domain.Bumped{}, gerr.Wrap(gerr.ErrInvalidInput, "bumped version %d was already restored as %s", b.Seq, b.RestoredAs)
	}
	snap := b.Snapshot
	if version != "" {
		if err := ValidateVersion(version); err != nil {
			return domain.Snapshot{}, domain.Bumped{}, err
		}
		snap.Version = version
		if err := s.repo.Create(ctx, snap); err != nil {
			if errors.Is(err, gerr.ErrVersionExists) {
				return domain.Snapshot{}, domain.Bumped{}, gerr.Wrap(gerr.ErrVersionExists, "%q is taken; pick another with --version, or leave it out to get %s-a, %s-b, ...", version, b.Snapshot.Version, b.Snapshot.Version)
			}
			return domain.Snapshot{}, domain.Bumped{}, err
		}
	} else {
		placed := false
		for n := 0; n < 100000 && !placed; n++ {
			snap.Version = b.Snapshot.Version
			if n > 0 {
				snap.Version += "-" + Suffix(n)
			}
			err := s.repo.Create(ctx, snap)
			switch {
			case err == nil:
				placed = true
			case !errors.Is(err, gerr.ErrVersionExists):
				return domain.Snapshot{}, domain.Bumped{}, err
			}
		}
		if !placed {
			return domain.Snapshot{}, domain.Bumped{}, gerr.Wrap(gerr.ErrVersionExists, "%q", b.Snapshot.Version)
		}
	}
	b.Restored, b.RestoredAs, b.RestoredAt = true, snap.Version, s.now().UTC()
	if err := s.bumped.Update(ctx, b); err != nil {
		_ = s.repo.Delete(ctx, snap.ID)
		return domain.Snapshot{}, domain.Bumped{}, err
	}
	s.audit.Record(ctx, domain.AuditEntry{UserID: actor.ID, Action: audit.ActionSnapshotRestored, Resource: "snapshot:" + snap.ID})
	return snap, b, nil
}
