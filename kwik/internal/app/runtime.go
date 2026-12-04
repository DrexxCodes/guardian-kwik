package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
	"github.com/drexx-technologies/kwik/internal/node"
	"github.com/drexx-technologies/kwik/internal/nodert"
)

// Runtimes returns the Node runtime manager.
func (a *App) Runtimes() *nodert.Manager {
	if a.NodeRuntimes != nil {
		return a.NodeRuntimes
	}
	dist := a.Cfg.NodeDist
	if dist == "" {
		dist = "https://nodejs.org/dist"
	}
	return nodert.New(a.Cfg.RuntimesDir(), dist)
}

// RuntimeInstallResult reports an install.
type RuntimeInstallResult struct {
	Version    string `json:"version"`
	Downloaded bool   `json:"downloaded"`
	Path       string `json:"path"`
}

// RuntimeInstall installs a Node runtime ("22", "22.11.0", "lts", "latest").
func (a *App) RuntimeInstall(ctx context.Context, spec string) (*RuntimeInstallResult, error) {
	m := a.Runtimes()
	v, downloaded, err := m.Install(ctx, spec)
	if err != nil {
		return nil, err
	}
	return &RuntimeInstallResult{Version: v, Downloaded: downloaded, Path: m.BinDir(v)}, nil
}

// RuntimeInfo describes an installed runtime.
type RuntimeInfo struct {
	Version string `json:"version"`
	Path    string `json:"path"`
	Active  bool   `json:"active"` // matches this project's kwik.yaml
}

// RuntimeList lists installed runtimes and marks the one this project uses.
func (a *App) RuntimeList(dir string) ([]RuntimeInfo, error) {
	m := a.Runtimes()
	have, err := m.Installed()
	if err != nil {
		return nil, err
	}
	proj, _, _ := lockfile.ReadProjectConfig(dir)
	active, _ := m.Find(proj.Node)
	if proj.Node == "" {
		active = ""
	}
	out := make([]RuntimeInfo, 0, len(have))
	for _, v := range have {
		out = append(out, RuntimeInfo{Version: v, Path: m.BinDir(v), Active: v == active})
	}
	return out, nil
}

// RuntimeUse records the Node version for this project in kwik.yaml. The
// runtime must already be installed; "lts" and "latest" are recorded as the
// concrete installed version so the project stays reproducible.
func (a *App) RuntimeUse(dir, spec string) (string, error) {
	m := a.Runtimes()
	query := spec
	if spec == "lts" || spec == "latest" {
		have, _ := m.Installed()
		if len(have) == 0 {
			return "", kerr.Wrap(kerr.ErrRuntimeNotInstalled, "run `kwik runtime install %s` first", spec)
		}
		query = have[len(have)-1]
	}
	v, ok := m.Find(query)
	if !ok {
		return "", kerr.Wrap(kerr.ErrRuntimeNotInstalled, "node %s; run `kwik runtime install %s` first", spec, spec)
	}
	if spec == "lts" || spec == "latest" {
		spec = v
	}
	return spec, a.setNode(dir, spec)
}

// setNode writes runtime.node into kwik.yaml, creating the file if needed.
func (a *App) setNode(dir, spec string) error {
	proj, exists, err := lockfile.ReadProjectConfig(dir)
	if err != nil {
		return err
	}
	if !exists {
		name := "project"
		if pj, err := node.Read(dir); err == nil && pj.Name != "" {
			name = pj.Name
		} else {
			name = filepath.Base(abs(dir))
		}
		proj = lockfile.ProjectConfig{Name: name, Manager: "kwik"}
	}
	proj.Node = spec
	return os.WriteFile(filepath.Join(dir, lockfile.ConfigFile), proj.Render(), 0o644)
}

// RuntimeRemove deletes an installed runtime by exact version.
func (a *App) RuntimeRemove(version string) error { return a.Runtimes().Remove(version) }

// SetProjectNode is used by `kwik init --node`.
func (a *App) SetProjectNode(dir, spec string) error { return a.setNode(dir, spec) }
