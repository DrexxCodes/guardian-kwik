package jsonstore

import (
	"context"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/ids"
)

type permissionRepo struct{ c *collection[permissionRecord] }

func newPermissionRepo(path string) (*permissionRepo, error) {
	c, err := openCollection[permissionRecord](path)
	return &permissionRepo{c: c}, err
}

func permKey(projectID, userID string) string { return projectID + "|" + userID }

func (r *permissionRepo) Set(_ context.Context, p domain.Permission) error {
	return r.c.write(func(m map[string]permissionRecord) error {
		m[permKey(p.ProjectID, p.UserID)] = permissionRecord{ProjectID: p.ProjectID, UserID: p.UserID, Role: string(p.Role)}
		return nil
	})
}

func (r *permissionRepo) Get(_ context.Context, projectID, userID string) (domain.Role, bool, error) {
	rec, ok := r.c.get(permKey(projectID, userID))
	if !ok {
		return "", false, nil
	}
	return domain.Role(rec.Role), true, nil
}

func (r *permissionRepo) ListByUser(_ context.Context, userID string) ([]domain.Permission, error) {
	var out []domain.Permission
	for _, rec := range r.c.list() {
		if rec.UserID == userID {
			out = append(out, domain.Permission{ProjectID: rec.ProjectID, UserID: rec.UserID, Role: domain.Role(rec.Role)})
		}
	}
	return out, nil
}

func (r *permissionRepo) DeleteByProject(_ context.Context, projectID string) error {
	return r.c.write(func(m map[string]permissionRecord) error {
		for k, rec := range m {
			if rec.ProjectID == projectID {
				delete(m, k)
			}
		}
		return nil
	})
}

type machineRepo struct{ c *collection[machineRecord] }

func newMachineRepo(path string) (*machineRepo, error) {
	c, err := openCollection[machineRecord](path)
	return &machineRepo{c: c}, err
}

func (r *machineRepo) Upsert(_ context.Context, mach domain.Machine) (domain.Machine, error) {
	var stored domain.Machine
	err := r.c.write(func(m map[string]machineRecord) error {
		for id, rec := range m {
			if rec.UserID == mach.UserID && rec.Name == mach.Name && rec.Hostname == mach.Hostname {
				rec.Platform, rec.Architecture = mach.Platform, mach.Architecture
				rec.GuardianVersion, rec.LastSeen = mach.GuardianVersion, mach.LastSeen
				m[id] = rec
				stored = rec.domain()
				return nil
			}
		}
		mach.ID = ids.New("mch")
		m[mach.ID] = toMachineRecord(mach)
		stored = mach
		return nil
	})
	return stored, err
}

func (r *machineRepo) ListByUser(_ context.Context, userID string) ([]domain.Machine, error) {
	var out []domain.Machine
	for _, rec := range r.c.list() {
		if rec.UserID == userID {
			out = append(out, rec.domain())
		}
	}
	return out, nil
}

type auditRepo struct{ c *collection[auditRecord] }

func newAuditRepo(path string) (*auditRepo, error) {
	c, err := openCollection[auditRecord](path)
	return &auditRepo{c: c}, err
}

func (r *auditRepo) Append(_ context.Context, e domain.AuditEntry) error {
	return r.c.write(func(m map[string]auditRecord) error {
		m[e.ID] = auditRecord{ID: e.ID, UserID: e.UserID, MachineID: e.MachineID, Action: e.Action, Resource: e.Resource, At: e.At}
		return nil
	})
}
