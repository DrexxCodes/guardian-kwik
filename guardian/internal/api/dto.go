package api

import (
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/models"
)

func toUser(u domain.User) models.UserResponse {
	return models.UserResponse{ID: u.ID, Username: u.Username, Admin: u.Admin}
}

func toProject(p domain.Project) models.ProjectResponse {
	return models.ProjectResponse{ID: p.ID, Name: p.Name, Slug: p.Slug, Owner: p.Owner, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func toSnapshot(s domain.Snapshot) models.SnapshotResponse {
	return models.SnapshotResponse{
		ID: s.ID, ProjectID: s.ProjectID, Version: s.Version, CreatedAt: s.CreatedAt, CreatedBy: s.CreatedBy,
		MachineID: s.MachineID, ManifestHash: s.ManifestHash, ArchiveHash: s.ArchiveHash,
		Size: s.Size, ArchiveSize: s.ArchiveSize, FileCount: s.FileCount,
	}
}

func toMachine(m domain.Machine) models.MachineResponse {
	return models.MachineResponse{
		ID: m.ID, Name: m.Name, Hostname: m.Hostname, Platform: m.Platform, Architecture: m.Architecture,
		GuardianVersion: m.GuardianVersion, LastSeen: m.LastSeen, CreatedAt: m.CreatedAt,
	}
}
