package jsonstore

import (
	"time"

	"github.com/drexx-technologies/guardian/internal/domain"
)

// Records are the persisted shape. They are separate from domain types so
// storage details never leak into the application layer.

type projectRecord struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Owner     string    `json:"owner"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (r projectRecord) domain() domain.Project {
	return domain.Project{ID: r.ID, Name: r.Name, Slug: r.Slug, Owner: r.Owner, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func toProjectRecord(p domain.Project) projectRecord {
	return projectRecord{ID: p.ID, Name: p.Name, Slug: p.Slug, Owner: p.Owner, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

type snapshotRecord struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"project"`
	Version      string    `json:"version"`
	CreatedBy    string    `json:"created_by"`
	MachineID    string    `json:"machine"`
	ManifestHash string    `json:"manifest_hash"`
	ArchiveHash  string    `json:"archive_hash"`
	Size         int64     `json:"size"`
	ArchiveSize  int64     `json:"archive_size"`
	FileCount    int       `json:"file_count"`
	CreatedAt    time.Time `json:"created_at"`
	Channel      string    `json:"channel,omitempty"`
	Message      string    `json:"message,omitempty"`
}

func (r snapshotRecord) domain() domain.Snapshot {
	return domain.Snapshot{
		ID: r.ID, ProjectID: r.ProjectID, Version: r.Version, CreatedBy: r.CreatedBy,
		MachineID: r.MachineID, ManifestHash: r.ManifestHash, ArchiveHash: r.ArchiveHash,
		Size: r.Size, ArchiveSize: r.ArchiveSize, FileCount: r.FileCount, CreatedAt: r.CreatedAt,
		Channel: domain.Channel(r.Channel), Message: r.Message,
	}
}

func toSnapshotRecord(s domain.Snapshot) snapshotRecord {
	return snapshotRecord{
		ID: s.ID, ProjectID: s.ProjectID, Version: s.Version, CreatedBy: s.CreatedBy,
		MachineID: s.MachineID, ManifestHash: s.ManifestHash, ArchiveHash: s.ArchiveHash,
		Size: s.Size, ArchiveSize: s.ArchiveSize, FileCount: s.FileCount, CreatedAt: s.CreatedAt,
		Channel: string(s.Channel), Message: s.Message,
	}
}

type userRecord struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"password_hash"`
	Admin        bool      `json:"admin"`
	CreatedAt    time.Time `json:"created_at"`
}

func (r userRecord) domain() domain.User {
	return domain.User{ID: r.ID, Username: r.Username, PasswordHash: r.PasswordHash, Admin: r.Admin, CreatedAt: r.CreatedAt}
}

func toUserRecord(u domain.User) userRecord {
	return userRecord{ID: u.ID, Username: u.Username, PasswordHash: u.PasswordHash, Admin: u.Admin, CreatedAt: u.CreatedAt}
}

type sessionRecord struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user"`
	TokenHash string    `json:"token_hash"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (r sessionRecord) domain() domain.Session {
	return domain.Session{ID: r.ID, UserID: r.UserID, TokenHash: r.TokenHash, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt}
}

type submissionRecord struct {
	ID              string         `json:"id"`
	Seq             int            `json:"seq"`
	ProjectID       string         `json:"project"`
	Author          string         `json:"author"`
	AuthorName      string         `json:"author_name"`
	Message         string         `json:"message,omitempty"`
	ProposedVersion string         `json:"proposed_version,omitempty"`
	BaseVersion     string         `json:"base_version,omitempty"`
	Status          string         `json:"status"`
	ResolvedBy      string         `json:"resolved_by,omitempty"`
	ResolvedByName  string         `json:"resolved_by_name,omitempty"`
	ResolvedAt      time.Time      `json:"resolved_at,omitempty"`
	ApprovedVersion string         `json:"approved_version,omitempty"`
	Snapshot        snapshotRecord `json:"snapshot"`
	CreatedAt       time.Time      `json:"created_at"`
}

func (r submissionRecord) domain() domain.Submission {
	return domain.Submission{
		ID: r.ID, Seq: r.Seq, ProjectID: r.ProjectID, Author: r.Author, AuthorName: r.AuthorName,
		Message: r.Message, ProposedVersion: r.ProposedVersion, BaseVersion: r.BaseVersion,
		Status: domain.SubmissionStatus(r.Status), ResolvedBy: r.ResolvedBy, ResolvedByName: r.ResolvedByName,
		ResolvedAt: r.ResolvedAt, ApprovedVersion: r.ApprovedVersion, Snapshot: r.Snapshot.domain(), CreatedAt: r.CreatedAt,
	}
}

func toSubmissionRecord(s domain.Submission) submissionRecord {
	return submissionRecord{
		ID: s.ID, Seq: s.Seq, ProjectID: s.ProjectID, Author: s.Author, AuthorName: s.AuthorName,
		Message: s.Message, ProposedVersion: s.ProposedVersion, BaseVersion: s.BaseVersion,
		Status: string(s.Status), ResolvedBy: s.ResolvedBy, ResolvedByName: s.ResolvedByName,
		ResolvedAt: s.ResolvedAt, ApprovedVersion: s.ApprovedVersion, Snapshot: toSnapshotRecord(s.Snapshot), CreatedAt: s.CreatedAt,
	}
}

type bumpedRecord struct {
	ID         string         `json:"id"`
	Seq        int            `json:"seq"`
	ProjectID  string         `json:"project"`
	Snapshot   snapshotRecord `json:"snapshot"`
	BumpedBy   string         `json:"bumped_by"`
	BumpedName string         `json:"bumped_by_name"`
	BumpedAt   time.Time      `json:"bumped_at"`
	ReplacedBy string         `json:"replaced_by,omitempty"`
	Restored   bool           `json:"restored,omitempty"`
	RestoredAs string         `json:"restored_as,omitempty"`
	RestoredAt time.Time      `json:"restored_at,omitempty"`
}

func (r bumpedRecord) domain() domain.Bumped {
	return domain.Bumped{
		ID: r.ID, Seq: r.Seq, ProjectID: r.ProjectID, Snapshot: r.Snapshot.domain(), BumpedBy: r.BumpedBy,
		BumpedName: r.BumpedName, BumpedAt: r.BumpedAt, ReplacedBy: r.ReplacedBy,
		Restored: r.Restored, RestoredAs: r.RestoredAs, RestoredAt: r.RestoredAt,
	}
}

func toBumpedRecord(b domain.Bumped) bumpedRecord {
	return bumpedRecord{
		ID: b.ID, Seq: b.Seq, ProjectID: b.ProjectID, Snapshot: toSnapshotRecord(b.Snapshot), BumpedBy: b.BumpedBy,
		BumpedName: b.BumpedName, BumpedAt: b.BumpedAt, ReplacedBy: b.ReplacedBy,
		Restored: b.Restored, RestoredAs: b.RestoredAs, RestoredAt: b.RestoredAt,
	}
}

type machineRecord struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user"`
	Name            string    `json:"name"`
	Hostname        string    `json:"hostname"`
	Platform        string    `json:"platform"`
	Architecture    string    `json:"architecture"`
	GuardianVersion string    `json:"guardian_version"`
	LastSeen        time.Time `json:"last_seen"`
	CreatedAt       time.Time `json:"created_at"`
}

func (r machineRecord) domain() domain.Machine {
	return domain.Machine{
		ID: r.ID, UserID: r.UserID, Name: r.Name, Hostname: r.Hostname, Platform: r.Platform,
		Architecture: r.Architecture, GuardianVersion: r.GuardianVersion, LastSeen: r.LastSeen, CreatedAt: r.CreatedAt,
	}
}

func toMachineRecord(m domain.Machine) machineRecord {
	return machineRecord{
		ID: m.ID, UserID: m.UserID, Name: m.Name, Hostname: m.Hostname, Platform: m.Platform,
		Architecture: m.Architecture, GuardianVersion: m.GuardianVersion, LastSeen: m.LastSeen, CreatedAt: m.CreatedAt,
	}
}

type auditRecord struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user"`
	MachineID string    `json:"machine"`
	Action    string    `json:"action"`
	Resource  string    `json:"resource"`
	At        time.Time `json:"timestamp"`
}
