// Package api is Guardian's HTTP transport. Handlers decode requests, call
// application services through the small interfaces below, and encode DTOs.
// They contain no business logic and no role checks.
package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/snapshots"
	"time"
)

// AuthService is what the API needs from authentication.
type AuthService interface {
	Login(ctx context.Context, username, password string) (string, domain.User, time.Time, error)
	Authenticate(ctx context.Context, token string) (domain.User, error)
	Logout(ctx context.Context, actor domain.User, token string) error
}

// ProjectService is what the API needs from projects.
type ProjectService interface {
	Create(ctx context.Context, actor domain.User, name string) (domain.Project, error)
	List(ctx context.Context, actor domain.User) ([]domain.Project, error)
	Get(ctx context.Context, actor domain.User, ref string) (domain.Project, error)
	Delete(ctx context.Context, actor domain.User, ref string) error
	RoleOf(actor domain.User, p domain.Project) domain.Role
}

// SnapshotService is what the API needs from snapshots.
type SnapshotService interface {
	Register(ctx context.Context, actor domain.User, project string, req snapshots.RegisterRequest) (snapshots.RegisterResult, error)
	Submit(ctx context.Context, actor domain.User, project string, req snapshots.SubmitRequest) (domain.Submission, error)
	ListSubmissions(ctx context.Context, actor domain.User, project string, includeResolved bool) ([]domain.Submission, error)
	GetSubmission(ctx context.Context, actor domain.User, id string) (domain.Submission, error)
	DismissSubmission(ctx context.Context, actor domain.User, id string) (domain.Submission, error)
	ListBumped(ctx context.Context, actor domain.User, project string, all bool) ([]domain.Bumped, error)
	RestoreBumped(ctx context.Context, actor domain.User, project, ref, version string) (domain.Snapshot, domain.Bumped, error)
	List(ctx context.Context, actor domain.User, project string) ([]domain.Snapshot, error)
	GetByVersion(ctx context.Context, actor domain.User, project, version string) (domain.Snapshot, error)
	Get(ctx context.Context, actor domain.User, id string) (domain.Snapshot, error)
	Delete(ctx context.Context, actor domain.User, id string) error
	Manifest(ctx context.Context, actor domain.User, id string) (io.ReadCloser, error)
	Archive(ctx context.Context, actor domain.User, id string) (io.ReadCloser, int64, error)
}

// ObjectService is what the API needs from object storage.
type ObjectService interface {
	Put(ctx context.Context, actor domain.User, hash string, r io.Reader) (bool, error)
	Has(ctx context.Context, actor domain.User, hash string) (bool, error)
	Get(ctx context.Context, actor domain.User, hash string) (io.ReadCloser, error)
	Missing(ctx context.Context, actor domain.User, hashes []string) ([]string, error)
	PutArchive(ctx context.Context, actor domain.User, hash string, r io.Reader) (bool, error)
	HasArchive(ctx context.Context, actor domain.User, hash string) (bool, error)
}

// MachineService is what the API needs from machine registration.
type MachineService interface {
	Register(ctx context.Context, actor domain.User, m domain.Machine) (domain.Machine, error)
	List(ctx context.Context, actor domain.User) ([]domain.Machine, error)
}

// Deps are the services and settings the API is built from.
type Deps struct {
	Auth      AuthService
	Projects  ProjectService
	Snapshots SnapshotService
	Objects   ObjectService
	Machines  MachineService
	Logger    *slog.Logger
	Version   string
	// MaxUploadBytes caps one object or archive upload (0 = unlimited).
	MaxUploadBytes int64
}

// Server serves the /v1 API.
type Server struct {
	d   Deps
	mux *http.ServeMux
}

// New returns the API handler with logging and panic recovery applied.
func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	s := &Server{d: d, mux: http.NewServeMux()}
	s.routes()
	return recoverMiddleware(d.Logger, logMiddleware(d.Logger, s.mux))
}

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /v1/health", s.public(s.health))

	m.HandleFunc("POST /v1/auth/login", s.public(s.login))
	m.HandleFunc("POST /v1/auth/logout", s.authed(s.logout))
	m.HandleFunc("GET /v1/auth/me", s.authed(s.me))

	m.HandleFunc("GET /v1/projects", s.authed(s.listProjects))
	m.HandleFunc("POST /v1/projects", s.authed(s.createProject))
	m.HandleFunc("GET /v1/projects/{id}", s.authed(s.getProject))
	m.HandleFunc("DELETE /v1/projects/{id}", s.authed(s.deleteProject))

	m.HandleFunc("GET /v1/projects/{id}/snapshots", s.authed(s.listSnapshots))
	m.HandleFunc("POST /v1/projects/{id}/snapshots", s.authed(s.createSnapshot))
	m.HandleFunc("GET /v1/projects/{id}/snapshots/{version}", s.authed(s.getSnapshotByVersion))

	m.HandleFunc("POST /v1/projects/{id}/submissions", s.authed(s.submitSnapshot))
	m.HandleFunc("GET /v1/projects/{id}/submissions", s.authed(s.listSubmissions))
	m.HandleFunc("GET /v1/submissions/{id}", s.authed(s.getSubmission))
	m.HandleFunc("POST /v1/submissions/{id}/dismiss", s.authed(s.dismissSubmission))

	m.HandleFunc("GET /v1/projects/{id}/bumped", s.authed(s.listBumped))
	m.HandleFunc("POST /v1/projects/{id}/bumped/{ref}/restore", s.authed(s.restoreBumped))

	m.HandleFunc("DELETE /v1/snapshots/{id}", s.authed(s.deleteSnapshot))
	m.HandleFunc("GET /v1/snapshots/{id}/manifest", s.authed(s.snapshotManifest))
	m.HandleFunc("GET /v1/snapshots/{id}/archive", s.authed(s.snapshotArchive))

	m.HandleFunc("POST /v1/objects/missing", s.authed(s.missingObjects))
	m.HandleFunc("HEAD /v1/objects/{hash}", s.authed(s.headObject))
	m.HandleFunc("GET /v1/objects/{hash}", s.authed(s.getObject))
	m.HandleFunc("PUT /v1/objects/{hash}", s.authed(s.putObject))
	m.HandleFunc("HEAD /v1/archives/{hash}", s.authed(s.headArchive))
	m.HandleFunc("PUT /v1/archives/{hash}", s.authed(s.putArchive))

	m.HandleFunc("GET /v1/machines", s.authed(s.listMachines))
	m.HandleFunc("POST /v1/machines", s.authed(s.registerMachine))

	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.writeError(w, r, errNoRoute)
	})
}
