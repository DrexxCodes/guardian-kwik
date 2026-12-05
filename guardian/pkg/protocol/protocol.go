// Package protocol defines the Guardian protocol as a transport-independent
// Go interface. HTTP (pkg/client) is the first transport; others (unix
// sockets, QUIC, WebSocket streaming) can implement the same interface
// without touching application code.
package protocol

import (
	"context"
	"io"

	"github.com/drexx-technologies/guardian/pkg/models"
)

// Operation names the conceptual protocol operations.
type Operation string

// Conceptual protocol operations.
const (
	OpDiscover        Operation = "DISCOVER"
	OpConnect         Operation = "CONNECT"
	OpAuthenticate    Operation = "AUTHENTICATE"
	OpProjectCreate   Operation = "PROJECT.CREATE"
	OpProjectList     Operation = "PROJECT.LIST"
	OpProjectDelete   Operation = "PROJECT.DELETE"
	OpSnapshotCreate  Operation = "SNAPSHOT.CREATE"
	OpSnapshotList    Operation = "SNAPSHOT.LIST"
	OpSnapshotGet     Operation = "SNAPSHOT.GET"
	OpSnapshotDelete  Operation = "SNAPSHOT.DELETE"
	OpObjectPut       Operation = "OBJECT.PUT"
	OpObjectGet       Operation = "OBJECT.GET"
	OpObjectHas       Operation = "OBJECT.HAS"
	OpPackagePublish  Operation = "PACKAGE.PUBLISH"
	OpPackageList     Operation = "PACKAGE.LIST"
	OpPackageGet      Operation = "PACKAGE.GET"
	OpMachineRegister Operation = "MACHINE.REGISTER"
	OpMachineList     Operation = "MACHINE.LIST"
)

// Client is everything an application needs from a Guardian server.
// All errors are typed (see pkg/gerr).
type Client interface {
	Health(ctx context.Context) (models.HealthResponse, error)

	Login(ctx context.Context, req models.LoginRequest) (models.LoginResponse, error)
	Logout(ctx context.Context) error
	Me(ctx context.Context) (models.UserResponse, error)

	CreateProject(ctx context.Context, name string) (models.ProjectResponse, error)
	ListProjects(ctx context.Context) ([]models.ProjectResponse, error)
	GetProject(ctx context.Context, ref string) (models.ProjectResponse, error)
	DeleteProject(ctx context.Context, ref string) error

	CreateSnapshot(ctx context.Context, project string, req models.CreateSnapshotRequest) (models.SnapshotResponse, error)
	ListSnapshots(ctx context.Context, project string) ([]models.SnapshotResponse, error)
	// GetSnapshot resolves a version; "latest" means it is the newest snapshot.
	GetSnapshot(ctx context.Context, project, version string) (models.SnapshotResponse, error)
	DeleteSnapshot(ctx context.Context, snapshotID string) error
	GetManifest(ctx context.Context, snapshotID string) (models.Manifest, error)
	// DownloadArchive streams the archive and reports its size (-1 if unknown).
	DownloadArchive(ctx context.Context, snapshotID string) (io.ReadCloser, int64, error)

	// SubmitSnapshot is how a contributor pushes: it creates a pending
	// submission for the creator, never a version.
	SubmitSnapshot(ctx context.Context, project string, req models.SubmitRequest) (models.SubmissionResponse, error)
	// ListSubmissions returns pending submissions (all of them if all is set).
	// The creator sees everyone's, a contributor only their own.
	ListSubmissions(ctx context.Context, project string, all bool) ([]models.SubmissionResponse, error)
	GetSubmission(ctx context.Context, id string) (models.SubmissionResponse, error)
	DismissSubmission(ctx context.Context, id string) (models.SubmissionResponse, error)
	// ListBumped and RestoreBumped manage versions replaced by forced pushes.
	ListBumped(ctx context.Context, project string, all bool) ([]models.BumpedResponse, error)
	RestoreBumped(ctx context.Context, project, ref, version string) (models.RestoreBumpedResponse, error)

	MissingObjects(ctx context.Context, hashes []string) ([]string, error)
	PutObject(ctx context.Context, hash string, r io.Reader, size int64) error
	HasArchive(ctx context.Context, hash string) (bool, error)
	PutArchive(ctx context.Context, hash string, r io.Reader, size int64) error

	RegisterMachine(ctx context.Context, req models.RegisterMachineRequest) (models.MachineResponse, error)
	ListMachines(ctx context.Context) ([]models.MachineResponse, error)
}
