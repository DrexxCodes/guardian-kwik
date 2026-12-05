// Package models holds the public wire types (DTOs) of the Guardian API and
// the snapshot manifest file format. They are deliberately separate from the
// internal domain and database models.
package models

import "time"

// FileEntry describes one file inside a snapshot manifest.
type FileEntry struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
	Size int64  `json:"size"`
	Mode uint32 `json:"mode"`
}

// Manifest lists every file of a snapshot independently of the archive.
type Manifest struct {
	Version int         `json:"version"`
	Files   []FileEntry `json:"files"`
}

// ErrorBody is the JSON envelope of every API error.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail carries a stable machine code and a human message.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// HealthResponse is returned by GET /v1/health.
type HealthResponse struct {
	Status     string `json:"status"`
	Version    string `json:"version"`
	APIVersion string `json:"api_version"`
}

// LoginRequest authenticates a user.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// UserResponse describes an authenticated user.
type UserResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Admin    bool   `json:"admin"`
}

// LoginResponse returns a session token. The token is a secret.
type LoginResponse struct {
	Token     string       `json:"token"`
	ExpiresAt time.Time    `json:"expires_at"`
	User      UserResponse `json:"user"`
}

// CreateProjectRequest creates a project.
type CreateProjectRequest struct {
	Name string `json:"name"`
}

// ProjectResponse describes a project.
type ProjectResponse struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Owner string `json:"owner"`
	// Role is the caller's role on this project: "ctor" (creator) or "ctbr"
	// (contributor).
	Role      string    `json:"role,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ProjectListResponse lists projects.
type ProjectListResponse struct {
	Projects []ProjectResponse `json:"projects"`
}

// CreateSnapshotRequest registers a snapshot after its objects and archive
// have been uploaded.
type CreateSnapshotRequest struct {
	Version     string   `json:"version"`
	ArchiveHash string   `json:"archive_hash"`
	MachineID   string   `json:"machine_id,omitempty"`
	Manifest    Manifest `json:"manifest"`
	// Channel is alpha, beta, rc or prime (empty = prime).
	Channel string `json:"channel,omitempty"`
	Message string `json:"message,omitempty"`
	// Force replaces an existing version of the same name, keeping the old one
	// as a bumped version. Without it a taken name gets -a, -b, ... .
	Force bool `json:"force,omitempty"`
	// Approves is the id of the pending submission this push accepts.
	Approves string `json:"approves,omitempty"`
}

// SnapshotResponse describes a registered snapshot.
type SnapshotResponse struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"project_id"`
	Version      string    `json:"version"`
	CreatedAt    time.Time `json:"created_at"`
	CreatedBy    string    `json:"created_by"`
	MachineID    string    `json:"machine_id,omitempty"`
	ManifestHash string    `json:"manifest_hash"`
	ArchiveHash  string    `json:"archive_hash"`
	Size         int64     `json:"size"`
	ArchiveSize  int64     `json:"archive_size"`
	FileCount    int       `json:"file_count"`
	Channel      string    `json:"channel,omitempty"`
	Message      string    `json:"message,omitempty"`
	// RenamedFrom and BumpedRef are only set in the response to a push:
	// the requested version when a -a/-b suffix was added, and the list
	// number of the version a forced push replaced.
	RenamedFrom string `json:"renamed_from,omitempty"`
	BumpedRef   string `json:"bumped_ref,omitempty"`
}

// SnapshotListResponse lists snapshots, newest first.
type SnapshotListResponse struct {
	Snapshots []SnapshotResponse `json:"snapshots"`
}

// MissingObjectsRequest asks which object hashes the server does not have.
type MissingObjectsRequest struct {
	Hashes []string `json:"hashes"`
}

// MissingObjectsResponse answers MissingObjectsRequest.
type MissingObjectsResponse struct {
	Missing []string `json:"missing"`
}

// RegisterMachineRequest registers a developer machine.
type RegisterMachineRequest struct {
	Name            string `json:"name"`
	Hostname        string `json:"hostname"`
	Platform        string `json:"platform"`
	Architecture    string `json:"architecture"`
	GuardianVersion string `json:"guardian_version"`
}

// MachineResponse describes a registered machine.
type MachineResponse struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Hostname        string    `json:"hostname"`
	Platform        string    `json:"platform"`
	Architecture    string    `json:"architecture"`
	GuardianVersion string    `json:"guardian_version"`
	LastSeen        time.Time `json:"last_seen"`
	CreatedAt       time.Time `json:"created_at"`
}

// MachineListResponse lists machines.
type MachineListResponse struct {
	Machines []MachineResponse `json:"machines"`
}

// SubmitRequest hands a contributor's snapshot to the project creator.
type SubmitRequest struct {
	ArchiveHash string   `json:"archive_hash"`
	MachineID   string   `json:"machine_id,omitempty"`
	Manifest    Manifest `json:"manifest"`
	Message     string   `json:"message,omitempty"`
	// Version is an optional suggestion; the creator picks the real version.
	Version string `json:"version,omitempty"`
}

// SubmissionResponse describes a contributor's submission.
type SubmissionResponse struct {
	ID              string     `json:"id"`
	Seq             int        `json:"seq"`
	ProjectID       string     `json:"project_id"`
	Author          string     `json:"author"`
	AuthorID        string     `json:"author_id"`
	Message         string     `json:"message,omitempty"`
	ProposedVersion string     `json:"proposed_version,omitempty"`
	BaseVersion     string     `json:"base_version,omitempty"`
	Status          string     `json:"status"`
	ResolvedBy      string     `json:"resolved_by,omitempty"`
	ResolvedAt      *time.Time `json:"resolved_at,omitempty"`
	ApprovedVersion string     `json:"approved_version,omitempty"`
	ManifestHash    string     `json:"manifest_hash"`
	FileCount       int        `json:"file_count"`
	Size            int64      `json:"size"`
	CreatedAt       time.Time  `json:"created_at"`
}

// SubmissionListResponse lists submissions, oldest first.
type SubmissionListResponse struct {
	Submissions []SubmissionResponse `json:"submissions"`
}

// BumpedResponse describes a version that a forced push replaced.
type BumpedResponse struct {
	ID           string     `json:"id"`
	Seq          int        `json:"seq"`
	ProjectID    string     `json:"project_id"`
	Version      string     `json:"version"`
	SnapshotID   string     `json:"snapshot_id"`
	Channel      string     `json:"channel,omitempty"`
	Message      string     `json:"message,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	CreatedBy    string     `json:"created_by"`
	BumpedAt     time.Time  `json:"bumped_at"`
	BumpedBy     string     `json:"bumped_by"`
	ManifestHash string     `json:"manifest_hash"`
	FileCount    int        `json:"file_count"`
	Size         int64      `json:"size"`
	Restored     bool       `json:"restored,omitempty"`
	RestoredAs   string     `json:"restored_as,omitempty"`
	RestoredAt   *time.Time `json:"restored_at,omitempty"`
}

// BumpedListResponse lists bumped versions, oldest first.
type BumpedListResponse struct {
	Bumped []BumpedResponse `json:"bumped"`
}

// RestoreBumpedRequest restores a bumped version. An empty Version means
// "under its old name, or old-name-a, -b, ... if that is taken".
type RestoreBumpedRequest struct {
	Version string `json:"version,omitempty"`
}

// RestoreBumpedResponse returns the version that came back.
type RestoreBumpedResponse struct {
	Snapshot SnapshotResponse `json:"snapshot"`
	Bumped   BumpedResponse   `json:"bumped"`
}
