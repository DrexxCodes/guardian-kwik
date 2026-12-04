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
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Owner     string    `json:"owner"`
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
