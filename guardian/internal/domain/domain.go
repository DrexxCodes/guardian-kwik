// Package domain holds Guardian's core business entities. They carry no
// database or transport tags; persistence and API layers map to and from them.
package domain

import (
	"strings"
	"time"
)

// Role is a per-project role. There are exactly two.
type Role string

// Project roles. The creator is whoever made the project (the first to push
// it); everyone else on the server is a contributor.
const (
	RoleCreator     Role = "ctor"
	RoleContributor Role = "ctbr"
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool { return r == RoleCreator || r == RoleContributor }

// Label is the human name of the role.
func (r Role) Label() string {
	switch r {
	case RoleCreator:
		return "creator"
	case RoleContributor:
		return "contributor"
	}
	return string(r)
}

// Channel says how finished a version is. Prime is the stable release of a
// version number; alpha, beta and rc are pre-releases of it.
type Channel string

// Release channels.
const (
	ChannelPrime Channel = "prime"
	ChannelAlpha Channel = "alpha"
	ChannelBeta  Channel = "beta"
	ChannelRC    Channel = "rc"
)

// ParseChannel normalises a channel name; empty means prime.
func ParseChannel(s string) (Channel, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "prime":
		return ChannelPrime, true
	case "alpha":
		return ChannelAlpha, true
	case "beta":
		return ChannelBeta, true
	case "rc":
		return ChannelRC, true
	}
	return "", false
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
	// Channel is the release channel; empty means prime. Message is the note
	// left with the push. Both are fixed at creation like everything else.
	Channel Channel
	Message string
}

// SubmissionStatus is where a contributor's submission stands.
type SubmissionStatus string

// Submission states.
const (
	SubmissionPending   SubmissionStatus = "pending"
	SubmissionApproved  SubmissionStatus = "approved"
	SubmissionDismissed SubmissionStatus = "dismissed"
)

// Submission is a contributor's push. It is not a version: it waits for the
// project creator, who pulls it and pushes it back when approved. The
// snapshot inside keeps the content; its ID equals the submission ID.
type Submission struct {
	ID              string
	Seq             int // 1, 2, 3... per project; what people type
	ProjectID       string
	Author          string // user id
	AuthorName      string
	Message         string
	ProposedVersion string
	BaseVersion     string // newest version when it was submitted
	Status          SubmissionStatus
	ResolvedBy      string // user id
	ResolvedByName  string
	ResolvedAt      time.Time
	ApprovedVersion string
	Snapshot        Snapshot
	CreatedAt       time.Time
}

// Bumped is a version that a forced push replaced. Nothing is destroyed:
// the creator can list these and restore one under a free version name.
type Bumped struct {
	ID         string
	Seq        int // 1, 2, 3... per project
	ProjectID  string
	Snapshot   Snapshot // exactly as it was, with its original version
	BumpedBy   string   // user id
	BumpedName string
	BumpedAt   time.Time
	ReplacedBy string // id of the snapshot that took its version
	Restored   bool
	RestoredAs string
	RestoredAt time.Time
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
