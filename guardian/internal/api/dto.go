package api

import (
	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/models"
)

func toUser(u domain.User) models.UserResponse {
	return models.UserResponse{ID: u.ID, Username: u.Username, Admin: u.Admin}
}

func (s *Server) toProject(actor domain.User, p domain.Project) models.ProjectResponse {
	return models.ProjectResponse{
		ID: p.ID, Name: p.Name, Slug: p.Slug, Owner: p.Owner, Role: string(s.d.Projects.RoleOf(actor, p)),
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func toSnapshot(s domain.Snapshot) models.SnapshotResponse {
	return models.SnapshotResponse{
		ID: s.ID, ProjectID: s.ProjectID, Version: s.Version, CreatedAt: s.CreatedAt, CreatedBy: s.CreatedBy,
		MachineID: s.MachineID, ManifestHash: s.ManifestHash, ArchiveHash: s.ArchiveHash,
		Size: s.Size, ArchiveSize: s.ArchiveSize, FileCount: s.FileCount,
		Channel: string(s.Channel), Message: s.Message,
	}
}

func toSubmission(s domain.Submission) models.SubmissionResponse {
	out := models.SubmissionResponse{
		ID: s.ID, Seq: s.Seq, ProjectID: s.ProjectID, Author: s.AuthorName, AuthorID: s.Author, Message: s.Message,
		ProposedVersion: s.ProposedVersion, BaseVersion: s.BaseVersion, Status: string(s.Status),
		ResolvedBy: s.ResolvedByName, ApprovedVersion: s.ApprovedVersion, ManifestHash: s.Snapshot.ManifestHash,
		FileCount: s.Snapshot.FileCount, Size: s.Snapshot.Size, CreatedAt: s.CreatedAt,
	}
	if !s.ResolvedAt.IsZero() {
		t := s.ResolvedAt
		out.ResolvedAt = &t
	}
	return out
}

func toBumped(b domain.Bumped) models.BumpedResponse {
	out := models.BumpedResponse{
		ID: b.ID, Seq: b.Seq, ProjectID: b.ProjectID, Version: b.Snapshot.Version, SnapshotID: b.Snapshot.ID,
		Channel: string(b.Snapshot.Channel), Message: b.Snapshot.Message, CreatedAt: b.Snapshot.CreatedAt,
		CreatedBy: b.Snapshot.CreatedBy, BumpedAt: b.BumpedAt, BumpedBy: b.BumpedName,
		ManifestHash: b.Snapshot.ManifestHash, FileCount: b.Snapshot.FileCount, Size: b.Snapshot.Size,
		Restored: b.Restored, RestoredAs: b.RestoredAs,
	}
	if !b.RestoredAt.IsZero() {
		t := b.RestoredAt
		out.RestoredAt = &t
	}
	return out
}

func toMachine(m domain.Machine) models.MachineResponse {
	return models.MachineResponse{
		ID: m.ID, Name: m.Name, Hostname: m.Hostname, Platform: m.Platform, Architecture: m.Architecture,
		GuardianVersion: m.GuardianVersion, LastSeen: m.LastSeen, CreatedAt: m.CreatedAt,
	}
}
