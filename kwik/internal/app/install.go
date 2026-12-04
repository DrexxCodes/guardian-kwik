package app

import (
	"context"
	"path/filepath"
	"sort"

	"github.com/drexx-technologies/kwik/internal/installer"
	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
	"github.com/drexx-technologies/kwik/internal/materialize"
	"github.com/drexx-technologies/kwik/internal/node"
	"github.com/drexx-technologies/kwik/internal/registry"
	"github.com/drexx-technologies/kwik/internal/resolver"
)

// InstallOptions tune an install.
type InstallOptions struct {
	// CI installs strictly from a lockfile and never resolves anything new.
	CI bool
	// Offline uses only packages already in the store.
	Offline bool
}

// InstallResult summarizes an install.
type InstallResult struct {
	Packages    int      `json:"packages"`
	Downloaded  int      `json:"downloaded"`
	Installed   int      `json:"installed"`
	Unchanged   int      `json:"unchanged"`
	Removed     int      `json:"removed"`
	LockWritten bool     `json:"lock_written"`
	Source      string   `json:"source"` // kwik.lock, package-lock.json or registry
	Warnings    []string `json:"warnings,omitempty"`
}

// Install makes node_modules match package.json.
func (a *App) Install(ctx context.Context, dir string, opt InstallOptions) (*InstallResult, error) {
	pj, err := node.Read(dir)
	if err != nil {
		return nil, err
	}
	return a.sync(ctx, dir, pj, opt)
}

// sync resolves pj's dependencies (preferring prior locks), fills the store,
// writes kwik.lock and materializes node_modules.
func (a *App) sync(ctx context.Context, dir string, pj *node.PackageJSON, opt InstallOptions) (*InstallResult, error) {
	proj, _, err := lockfile.ReadProjectConfig(dir)
	if err != nil {
		return nil, err
	}
	prior, source, err := loadPrior(dir)
	if err != nil {
		return nil, err
	}
	if opt.CI && prior == nil {
		return nil, kerr.Wrap(kerr.ErrLockOutOfDate, "--ci needs kwik.lock or package-lock.json; run `kwik install` first")
	}
	resolveReg, downloadReg, err := a.regs(proj, opt.Offline)
	if err != nil {
		return nil, err
	}
	if opt.CI {
		resolveReg = registry.Offline{Reason: kerr.Wrap(kerr.ErrLockOutOfDate,
			"package.json asks for something the lockfile does not satisfy; run `kwik install` and commit kwik.lock")}
	}

	res := &InstallResult{Source: source}
	deps, optional := pj.AllDependencies()
	a.Rep.Stage("Resolving dependencies...")
	tree, err := resolver.Resolve(ctx, deps, optional, resolver.Options{
		Registry: resolveReg, Prior: prior,
		OnWarn: func(m string) { res.Warnings = append(res.Warnings, m); a.Rep.Warn(m) },
	})
	if err != nil {
		return nil, err
	}
	if source == "" || (prior != nil && !coversAll(prior, tree.Packages)) {
		res.Source = "registry"
	}

	inst := &installer.Installer{Store: a.Store, Registry: downloadReg, Workers: 4,
		OnFetch: func(n, v string) { a.Rep.Stage("  fetched " + n + "@" + v) }}
	a.Rep.Stage("Fetching packages...")
	got, err := inst.EnsureAll(ctx, tree.Packages)
	if err != nil {
		return nil, err
	}
	res.Downloaded, res.Packages = got.Downloaded, len(tree.Packages)

	lock := lockfile.New()
	keys := make([]string, 0, len(tree.Packages))
	for k := range tree.Packages {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	items := make([]materialize.Item, 0, len(keys))
	for _, k := range keys {
		e := tree.Packages[k]
		art := got.Artifacts[k]
		e.StoreID = art.Meta.StoreID
		if e.Integrity == "" {
			e.Integrity = art.Meta.Integrity
		}
		if e.Source == "package-lock" || e.Source == "" {
			e.Source = "npm"
		}
		lock.Packages[k] = e
		items = append(items, materialize.Item{Key: k, Artifact: art})
	}
	if err := a.check(ctx); err != nil {
		return nil, err
	}
	if !opt.CI {
		res.LockWritten, err = lockfile.Write(dir, lock)
		if err != nil {
			return nil, err
		}
	}
	a.Rep.Stage("Linking node_modules...")
	rep, err := materialize.Apply(dir, items)
	if err != nil {
		return nil, err
	}
	res.Installed, res.Unchanged, res.Removed = rep.Installed, rep.Unchanged, rep.Removed
	if err := a.recordEnvironment(dir, lock); err != nil {
		a.Rep.Warn("could not record environment: " + err.Error())
	}
	return res, nil
}

func coversAll(prior, now map[string]lockfile.Entry) bool {
	for k, e := range now {
		if p, ok := prior[k]; !ok || p.Version != e.Version {
			return false
		}
	}
	return true
}

// loadPrior prefers kwik.lock, then npm's package-lock.json.
func loadPrior(dir string) (map[string]lockfile.Entry, string, error) {
	if l, err := lockfile.Read(dir); err != nil {
		return nil, "", err
	} else if l != nil {
		return l.Packages, lockfile.FileName, nil
	}
	pl, err := node.ReadPackageLock(dir)
	if err != nil {
		return nil, "", err
	}
	if pl != nil {
		return pl, node.PackageLockFile, nil
	}
	return nil, "", nil
}

func abs(dir string) string {
	if p, err := filepath.Abs(dir); err == nil {
		return p
	}
	return dir
}
