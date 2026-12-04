// Package resolver builds the npm-style hoisted dependency tree for a project.
//
// The tree is keyed by node_modules path ("react", "a/node_modules/react").
// Placement follows Node's lookup rules: a dependency is satisfied by the
// nearest ancestor node_modules holding a compatible version, otherwise it
// is placed as high as it can go without being shadowed by an incompatible
// copy, and nested under its parent when it cannot.
//
// A prior lock (kwik.lock or package-lock.json) is honored: an entry whose
// version still satisfies the requested range is reused without asking the
// registry, which keeps installs reproducible and lets "--ci" run offline.
package resolver

import (
	"context"
	"runtime"
	"sort"
	"strings"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
	"github.com/drexx-technologies/kwik/internal/registry"
	"github.com/drexx-technologies/kwik/internal/semver"
)

// Options configure a resolution.
type Options struct {
	Registry registry.Registry
	// Prior are previously locked entries, keyed by node_modules path.
	Prior map[string]lockfile.Entry
	// OS and CPU use Node naming ("linux", "darwin", "win32", "x64", "arm64").
	// Empty values are derived from the Go runtime.
	OS, CPU string
	// OnWarn receives non-fatal notes (skipped optional packages).
	OnWarn func(string)
}

// Result is the resolved tree.
type Result struct {
	Packages map[string]lockfile.Entry
	// Bins holds each package's bin map as reported by the registry.
	Bins map[string]map[string]string
}

type node struct {
	key      string
	name     string
	entry    lockfile.Entry
	bin      map[string]string
	holder   *node
	children map[string]*node
}

type request struct {
	from     *node
	name     string
	spec     string
	optional bool
}

// Resolve resolves root dependencies (name -> spec) into a placed tree.
func Resolve(ctx context.Context, deps map[string]string, optional map[string]bool, opt Options) (*Result, error) {
	if opt.OS == "" {
		opt.OS = nodeOS(runtime.GOOS)
	}
	if opt.CPU == "" {
		opt.CPU = nodeCPU(runtime.GOARCH)
	}
	root := &node{children: map[string]*node{}}
	var queue []request
	push := func(from *node, d map[string]string, opt map[string]bool) {
		names := make([]string, 0, len(d))
		for n := range d {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			queue = append(queue, request{from: from, name: n, spec: d[n], optional: opt[n]})
		}
	}
	push(root, deps, optional)

	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, kerr.Wrap(kerr.ErrCancelled, "%v", err)
		}
		r := queue[0]
		queue = queue[1:]
		n, placed, err := place(ctx, r, opt)
		if err != nil {
			if r.optional && skippable(err) {
				if opt.OnWarn != nil {
					opt.OnWarn("skipping optional dependency " + r.name + ": " + err.Error())
				}
				continue
			}
			return nil, err
		}
		if n == nil || !placed {
			continue
		}
		optNames := map[string]bool{}
		for k := range n.entry.OptionalDependencies {
			optNames[k] = true
		}
		all := map[string]string{}
		for k, v := range n.entry.Dependencies {
			all[k] = v
		}
		for k, v := range n.entry.OptionalDependencies {
			all[k] = v
		}
		push(n, all, optNames)
	}

	res := &Result{Packages: map[string]lockfile.Entry{}, Bins: map[string]map[string]string{}}
	var walk func(n *node)
	walk = func(n *node) {
		for _, c := range n.children {
			res.Packages[c.key] = c.entry
			if len(c.bin) > 0 {
				res.Bins[c.key] = c.bin
			}
			walk(c)
		}
	}
	walk(root)
	return res, nil
}

func skippable(err error) bool {
	if _, ok := err.(errPlatform); ok {
		return true
	}
	switch kerr.Code(err) {
	case "package_not_found", "version_not_found", "not_in_store", "offline", "registry_unavailable":
		return true
	}
	return false
}

// place finds or creates the node satisfying r. placed is true when a new
// node was created (and so its own dependencies must be queued).
func place(ctx context.Context, r request, opt Options) (*node, bool, error) {
	if err := registry.CheckSpec(r.spec); err != nil {
		return nil, false, err
	}
	rng, rangeErr := semver.ParseRange(r.spec)
	target := r.from
	for l := r.from; l != nil; l = l.holder {
		if c, ok := l.children[r.name]; ok {
			if rangeErr == nil && satisfies(rng, c.entry.Version) {
				return c, false, nil
			}
			break
		}
		target = l
	}
	if c, ok := target.children[r.name]; ok { // incompatible copy already here
		return nil, false, kerr.Wrap(kerr.ErrInvalidInput, "cannot place %s@%s: %s is already installed at this level", r.name, r.spec, c.entry.Version)
	}
	key := r.name
	if target.key != "" {
		key = target.key + "/node_modules/" + r.name
	}
	entry, bin, plat, err := pick(ctx, key, r, rng, rangeErr, opt)
	if err != nil {
		return nil, false, err
	}
	if !Supported(plat.os, opt.OS) || !Supported(plat.cpu, opt.CPU) {
		return nil, false, errPlatform{r.name, entry.Version}
	}
	n := &node{key: key, name: r.name, entry: entry, bin: bin, holder: target, children: map[string]*node{}}
	target.children[r.name] = n
	return n, true, nil
}

type platform struct{ os, cpu []string }

// errPlatform marks a package that does not support this OS or CPU. It is
// only tolerated for optional dependencies.
type errPlatform struct{ name, version string }

func (e errPlatform) Error() string {
	return e.name + "@" + e.version + " does not support this platform"
}

// pick chooses the entry: the prior lock if it still satisfies, else the
// registry. Locked entries were platform-filtered when first resolved.
func pick(ctx context.Context, key string, r request, rng semver.Range, rangeErr error, opt Options) (lockfile.Entry, map[string]string, platform, error) {
	if p, ok := opt.Prior[key]; ok && rangeErr == nil && satisfies(rng, p.Version) {
		return p, nil, platform{}, nil
	}
	m, err := opt.Registry.Resolve(ctx, r.name, r.spec)
	if err != nil {
		return lockfile.Entry{}, nil, platform{}, err
	}
	return lockfile.Entry{
		Version: m.Version, Integrity: m.Integrity, Resolved: m.Resolved, Source: m.Source,
		Dependencies: m.Dependencies, OptionalDependencies: m.OptionalDependencies,
	}, m.Bin, platform{os: m.OS, cpu: m.CPU}, nil
}

func satisfies(r semver.Range, version string) bool {
	v, err := semver.Parse(version)
	return err == nil && r.Satisfies(v)
}

func nodeOS(goos string) string {
	if goos == "windows" {
		return "win32"
	}
	return goos
}

func nodeCPU(goarch string) string {
	switch goarch {
	case "amd64":
		return "x64"
	case "386":
		return "ia32"
	}
	return goarch
}

// Supported applies npm "os"/"cpu" semantics, including "!negation".
func Supported(list []string, have string) bool {
	if len(list) == 0 {
		return true
	}
	allowed := false
	for _, item := range list {
		if strings.HasPrefix(item, "!") {
			if item[1:] == have {
				return false
			}
			continue
		}
		if item == have {
			allowed = true
		}
	}
	for _, item := range list {
		if !strings.HasPrefix(item, "!") {
			return allowed
		}
	}
	return true
}
