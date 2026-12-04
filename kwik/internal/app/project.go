package app

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
	"github.com/drexx-technologies/kwik/internal/materialize"
	"github.com/drexx-technologies/kwik/internal/node"
	"github.com/drexx-technologies/kwik/internal/registry"
	"github.com/drexx-technologies/kwik/internal/semver"
	"github.com/drexx-technologies/kwik/internal/store"
)

var projNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Init creates package.json (if missing) and kwik.yaml. It never overwrites
// an existing package.json and never touches existing dependencies.
func (a *App) Init(dir, name string) (created []string, err error) {
	if name == "" {
		name = strings.ToLower(filepath.Base(abs(dir)))
		name = strings.Map(func(r rune) rune {
			if r == ' ' {
				return '-'
			}
			return r
		}, name)
	}
	if !projNameRE.MatchString(name) {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "project name %q must be lowercase letters, digits, dots, dashes or underscores", name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	pjPath := filepath.Join(dir, node.FileName)
	if _, err := os.Stat(pjPath); os.IsNotExist(err) {
		if err := node.Write(dir, node.New(name)); err != nil {
			return nil, err
		}
		created = append(created, node.FileName)
	} else if err == nil {
		if p, perr := node.Read(dir); perr == nil && p.Name != "" {
			name = p.Name
		}
	}
	cfgPath := filepath.Join(dir, lockfile.ConfigFile)
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		cfg := lockfile.ProjectConfig{Name: name, Manager: "kwik"}
		if err := os.WriteFile(cfgPath, cfg.Render(), 0o644); err != nil {
			return nil, err
		}
		created = append(created, lockfile.ConfigFile)
	}
	return created, nil
}

// ParseSpec splits "name", "name@1.2.3", "@scope/name" and "@scope/name@^1".
func ParseSpec(arg string) (name, spec string, err error) {
	arg = strings.TrimSpace(arg)
	name, spec = arg, ""
	if i := strings.LastIndex(arg, "@"); i > 0 {
		name, spec = arg[:i], arg[i+1:]
	}
	if err := (store.Key{Ecosystem: "npm", Name: name, Version: "0.0.0"}).Validate(); err != nil {
		return "", "", kerr.Wrap(kerr.ErrInvalidInput, "%q is not a valid package name", name)
	}
	if err := registry.CheckSpec(spec); err != nil {
		return "", "", err
	}
	return name, spec, nil
}

// AddOptions tune kwik add.
type AddOptions struct {
	Dev     bool
	Offline bool
}

// AddedPackage reports what was written to package.json.
type AddedPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Spec    string `json:"spec"`
	Dev     bool   `json:"dev"`
}

// AddResult is the outcome of Add or Link.
type AddResult struct {
	Added   []AddedPackage `json:"added"`
	Install *InstallResult `json:"install"`
}

// Add resolves each requested package, installs, and then records it in
// package.json. package.json is only rewritten after the install succeeds.
func (a *App) Add(ctx context.Context, dir string, args []string, opt AddOptions) (*AddResult, error) {
	if len(args) == 0 {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "name at least one package")
	}
	pj, err := node.Read(dir)
	if err != nil {
		return nil, err
	}
	proj, _, err := lockfile.ReadProjectConfig(dir)
	if err != nil {
		return nil, err
	}
	reg, _, err := a.regs(proj, opt.Offline)
	if err != nil {
		return nil, err
	}
	out := &AddResult{}
	for _, arg := range args {
		name, spec, err := ParseSpec(arg)
		if err != nil {
			return nil, err
		}
		m, err := reg.Resolve(ctx, name, spec)
		if err != nil {
			return nil, err
		}
		write := spec
		if spec == "" || !isRangeOrExact(spec) {
			write = "^" + m.Version // no spec or a dist-tag
		}
		pj.SetDependency(name, write, opt.Dev)
		out.Added = append(out.Added, AddedPackage{Name: name, Version: m.Version, Spec: write, Dev: opt.Dev})
	}
	out.Install, err = a.sync(ctx, dir, pj, InstallOptions{Offline: opt.Offline})
	if err != nil {
		return nil, err
	}
	if err := node.Write(dir, pj); err != nil {
		return nil, err
	}
	return out, nil
}

func isRangeOrExact(spec string) bool {
	if semver.IsExact(spec) {
		return true
	}
	_, err := semver.ParseRange(spec)
	return err == nil
}

// LinkOptions tune kwik link.
type LinkOptions struct {
	Dev bool
	// Confirm is asked before downloading an exact version that is missing
	// from the store. A nil Confirm means "no".
	Confirm func(prompt string) (bool, error)
}

// Link adds packages to the project using only what is in the store. If an
// exact version is requested but absent, it asks before downloading it.
func (a *App) Link(ctx context.Context, dir string, args []string, opt LinkOptions) (*AddResult, error) {
	if len(args) == 0 {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "name at least one package")
	}
	if _, err := node.Read(dir); err != nil {
		return nil, err
	}
	var offline, online []string
	for _, arg := range args {
		name, spec, err := ParseSpec(arg)
		if err != nil {
			return nil, err
		}
		_, rerr := registry.StoreRegistry{Store: a.Store}.Resolve(ctx, name, spec)
		switch {
		case rerr == nil:
			offline = append(offline, arg)
		case kerr.Code(rerr) == "not_in_store" && semver.IsExact(spec):
			ok := false
			if opt.Confirm != nil {
				if ok, err = opt.Confirm(name + "@" + spec + " is not in your store. Download it?"); err != nil {
					return nil, err
				}
			}
			if !ok {
				return nil, kerr.Wrap(kerr.ErrNotInStore, "%s@%s is not in the store and was not downloaded", name, spec)
			}
			online = append(online, arg)
		default:
			return nil, rerr
		}
	}
	merged := &AddResult{}
	for _, batch := range []struct {
		args    []string
		offline bool
	}{{offline, true}, {online, false}} {
		if len(batch.args) == 0 {
			continue
		}
		r, err := a.Add(ctx, dir, batch.args, AddOptions{Dev: opt.Dev, Offline: batch.offline})
		if err != nil {
			return nil, err
		}
		merged.Added = append(merged.Added, r.Added...)
		merged.Install = r.Install
	}
	return merged, nil
}

// RemoveResult reports kwik remove.
type RemoveResult struct {
	Removed []string       `json:"removed"`
	Install *InstallResult `json:"install"`
}

// Remove deletes dependencies from package.json and prunes node_modules and
// kwik.lock. Naming a package that is not a dependency is an error and
// changes nothing.
func (a *App) Remove(ctx context.Context, dir string, names []string, offline bool) (*RemoveResult, error) {
	if len(names) == 0 {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "name at least one package")
	}
	pj, err := node.Read(dir)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if !pj.RemoveDependency(n) {
			return nil, kerr.Wrap(kerr.ErrPackageNotFound, "%s is not a dependency of this project", n)
		}
	}
	res, err := a.sync(ctx, dir, pj, InstallOptions{Offline: offline})
	if err != nil {
		return nil, err
	}
	if err := node.Write(dir, pj); err != nil {
		return nil, err
	}
	return &RemoveResult{Removed: names, Install: res}, nil
}

// ListEntry is one direct dependency.
type ListEntry struct {
	Name      string `json:"name"`
	Spec      string `json:"spec"`
	Locked    string `json:"locked,omitempty"`
	Installed string `json:"installed,omitempty"`
	Dev       bool   `json:"dev,omitempty"`
}

// List reports the project's direct dependencies with locked and installed versions.
func (a *App) List(dir string) ([]ListEntry, error) {
	pj, err := node.Read(dir)
	if err != nil {
		return nil, err
	}
	lock, err := lockfile.Read(dir)
	if err != nil {
		return nil, err
	}
	installed, err := materialize.Installed(dir)
	if err != nil {
		return nil, err
	}
	var out []ListEntry
	add := func(m map[string]string, dev bool) {
		for n, s := range m {
			e := ListEntry{Name: n, Spec: s, Dev: dev, Installed: installed[n]}
			if lock != nil {
				e.Locked = lock.Packages[n].Version
			}
			out = append(out, e)
		}
	}
	add(pj.Dependencies, false)
	add(pj.OptionalDependencies, false)
	add(pj.DevDependencies, true)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// StoreEntry is a package in the shared store.
type StoreEntry struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Files   int    `json:"files"`
	Size    int64  `json:"size"`
}

// ListStore reports everything in the local store.
func (a *App) ListStore(ctx context.Context) ([]StoreEntry, error) {
	all, err := a.Store.List(ctx, "npm")
	if err != nil {
		return nil, err
	}
	out := make([]StoreEntry, 0, len(all))
	for _, p := range all {
		out = append(out, StoreEntry{p.Key.Name, p.Key.Version, p.Meta.Files, p.Meta.Size})
	}
	return out, nil
}
