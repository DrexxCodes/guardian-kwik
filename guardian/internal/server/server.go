// Package server wires Guardian's services into a runnable HTTP server.
// This is the only place concrete implementations are chosen.
package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/drexx-technologies/guardian/internal/api"
	"github.com/drexx-technologies/guardian/internal/audit"
	"github.com/drexx-technologies/guardian/internal/auth"
	"github.com/drexx-technologies/guardian/internal/machines"
	"github.com/drexx-technologies/guardian/internal/objects"
	"github.com/drexx-technologies/guardian/internal/projects"
	"github.com/drexx-technologies/guardian/internal/repository/jsonstore"
	"github.com/drexx-technologies/guardian/internal/snapshots"
	"github.com/drexx-technologies/guardian/internal/storage"
	"github.com/drexx-technologies/guardian/internal/version"
)

// Config configures a Guardian server.
type Config struct {
	Addr               string
	DataDir            string
	MaxUploadBytes     int64
	PasswordIterations int // 0 = default
	Logger             *slog.Logger
}

// DefaultConfig returns safe defaults.
func DefaultConfig() Config {
	return Config{Addr: ":8787", DataDir: "guardian-data", MaxUploadBytes: 4 << 30}
}

// Server is an assembled Guardian server.
type Server struct {
	cfg  Config
	auth *auth.Service
	http http.Handler
}

// New opens storage and assembles every service.
func New(cfg Config) (*Server, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	for _, sub := range []string{"metadata", "objects", "archives", "packages", "temporary"} {
		if err := os.MkdirAll(filepath.Join(cfg.DataDir, sub), 0o750); err != nil {
			return nil, err
		}
	}
	store, err := jsonstore.Open(filepath.Join(cfg.DataDir, "metadata"))
	if err != nil {
		return nil, err
	}
	objs, err := storage.NewFilesystemObjectStore(cfg.DataDir, cfg.MaxUploadBytes)
	if err != nil {
		return nil, err
	}
	arts, err := storage.NewFilesystemArtifactStore(cfg.DataDir, cfg.MaxUploadBytes)
	if err != nil {
		return nil, err
	}

	rec := audit.NewRecorder(store.Audit(), cfg.Logger)
	authSvc := auth.NewService(store.Users(), store.Sessions(), auth.NewPBKDF2Hasher(cfg.PasswordIterations), rec)
	authz := auth.NewAuthorizer(store.Projects())
	projSvc := projects.NewService(store.Projects(), store.Snapshots(), store.Submissions(), store.Bumped(), authz, rec)
	snapSvc := snapshots.NewService(store.Snapshots(), store.Submissions(), store.Bumped(), projSvc, objs, arts, rec)
	objSvc := objects.NewService(objs, arts, authz)
	machSvc := machines.NewService(store.Machines(), rec)

	handler := api.New(api.Deps{
		Auth: authSvc, Projects: projSvc, Snapshots: snapSvc, Objects: objSvc, Machines: machSvc,
		Logger: cfg.Logger, Version: version.Version, MaxUploadBytes: cfg.MaxUploadBytes,
	})
	return &Server{cfg: cfg, auth: authSvc, http: handler}, nil
}

// Handler returns the HTTP handler (used by tests).
func (s *Server) Handler() http.Handler { return s.http }

// Auth exposes the authentication service for bootstrap commands.
func (s *Server) Auth() *auth.Service { return s.auth }

// Run serves until ctx is cancelled, then shuts down gracefully.
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.Serve(ctx, ln)
}

// Serve serves on an existing listener until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{Handler: s.http, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	s.cfg.Logger.Info("guardian server listening", "event", "server_started", "addr", ln.Addr().String(), "version", version.Version)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		s.cfg.Logger.Info("guardian server stopped", "event", "server_stopped")
		return nil
	}
}
