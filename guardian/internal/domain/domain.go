// Package domain holds Guardian's core business entities. They carry no
// database or transport tags; persistence and API layers map to and from them.
package domain

import "time"

// Role is a per-project role.
type Role string

// Project roles, from most to least privileged.
const (
	RoleOwner     Role = "owner"
	RoleAdmin     Role = "admin"
	RoleDeveloper Role = "developer"
	RoleViewer    Role = "viewer"
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool {
	switch r {
	case RoleOwner, RoleAdmin, RoleDeveloper, RoleViewer:
		return true
	}
	return false
}

// User is a Guardian account. Admin grants server-wide access.
type User struct {
	ID           string
	Username     string
	PasswordHash string
	Admin        bool
	CreatedAt    time.Time
}

// Session is an issued token. Only the token hash is stored.
type Session struct {
	ID        string
	UserID    string
	TokenHash string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Project is a logical development project.
type Project struct {
	ID        string
	Name      string
	Slug      string
	Owner     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Permission grants a user a role on a project.
type Permission struct {
	ProjectID string
	UserID    string
	Role      Role
}

// Snapshot is an immutable record of a project's state. There is no way to
// update one: the repository interface offers no update operation.
type Snapshot struct {
	ID           string
	ProjectID    string
	Version      string
	CreatedBy    string
	MachineID    string
	ManifestHash string
	ArchiveHash  string
	Size         int64
	ArchiveSize  int64
	FileCount    int
	CreatedAt    time.Time
}

// Machine is a registered developer computer.
type Machine struct {
	ID              string
	UserID          string
	Name            string
	Hostname        string
	Platform        string
	Architecture    string
	GuardianVersion string
	LastSeen        time.Time
	CreatedAt       time.Time
}

// AuditEntry records a security-sensitive action. It never holds secrets.
type AuditEntry struct {
	ID        string
	UserID    string
	MachineID string
	Action    string
	Resource  string
	At        time.Time
}
