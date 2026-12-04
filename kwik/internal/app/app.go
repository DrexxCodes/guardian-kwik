// Package app is Kwik's application layer: init, install, add, link, list
// and clean. The CLI only parses flags and renders what this package returns.
package app

import (
	"context"
	"net/url"
	"strings"

	"github.com/drexx-technologies/kwik/internal/config"
	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
	"github.com/drexx-technologies/kwik/internal/nodert"
	"github.com/drexx-technologies/kwik/internal/registry"
	"github.com/drexx-technologies/kwik/internal/store"
)

// Reporter receives human-facing progress. All methods may be no-ops.
type Reporter interface {
	Stage(msg string)
	Warn(msg string)
}

type nopReporter struct{}

func (nopReporter) Stage(string) {}
func (nopReporter) Warn(string)  {}

// App wires configuration, the package store and registries.
type App struct {
	Cfg   config.Config
	Store store.PackageStore
	Rep   Reporter
	// RegistryURL overrides every other registry setting (the --registry flag).
	RegistryURL string
	// NodeRuntimes overrides the runtime manager (tests).
	NodeRuntimes *nodert.Manager
	// NewRegistry builds the online registry; tests can replace it.
	NewRegistry func(baseURL string) registry.Registry
}

// New builds an App with the filesystem store under cfg.
func New(cfg config.Config, rep Reporter) (*App, error) {
	st, err := store.NewFilesystemPackageStore(cfg.StoreDir())
	if err != nil {
		return nil, err
	}
	if rep == nil {
		rep = nopReporter{}
	}
	return &App{Cfg: cfg, Store: st, Rep: rep,
		NewRegistry: func(u string) registry.Registry { return registry.NewNPM(u) }}, nil
}

// registryURL picks flag > kwik.yaml > user config and rejects embedded
// credentials: tokens belong in user-level config, never in URLs or projects.
func (a *App) registryURL(proj lockfile.ProjectConfig) (string, error) {
	u := a.RegistryURL
	if u == "" {
		u = proj.Registry
	}
	if u == "" {
		u = a.Cfg.Registry
	}
	if u == "" {
		u = config.DefaultRegistry
	}
	parsed, err := url.Parse(u)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", kerr.Wrap(kerr.ErrInvalidInput, "registry must be an http(s) URL")
	}
	if parsed.User != nil {
		return "", kerr.Wrap(kerr.ErrInvalidInput, "registry URLs must not contain credentials")
	}
	return strings.TrimRight(u, "/"), nil
}

// regs returns the registry used to resolve and the one used to download.
func (a *App) regs(proj lockfile.ProjectConfig, offline bool) (resolve, download registry.Registry, err error) {
	if offline {
		return registry.StoreRegistry{Store: a.Store}, registry.Offline{}, nil
	}
	u, err := a.registryURL(proj)
	if err != nil {
		return nil, nil, err
	}
	r := a.NewRegistry(u)
	return r, r, nil
}

func (a *App) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return kerr.Wrap(kerr.ErrCancelled, "%v", err)
	}
	return nil
}
