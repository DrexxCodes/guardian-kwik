// Package materialize turns a resolved tree into a conventional node_modules.
//
// Packages become real directories (files hard-linked from the immutable
// store, copied when linking is impossible), not symlinks. Node, bundlers
// and editors therefore see exactly what npm would have produced, and
// transitive resolution keeps working. See docs/architecture/decisions.
package materialize

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/store"
)

// StateFile records what Kwik placed, so reinstalls are incremental like mad.
const StateFile = ".kwik-state.json"

// Item is one package placement to materialize.
type Item struct {
	Key      string // lock key: "react" or "a/node_modules/react"
	Artifact store.PackageArtifact
}

// Report summarizes a run.
type Report struct {
	Installed, Unchanged, Removed int
	Linked, Copied                int
}

type state struct {
	Version  int                   `json:"version"`
	Packages map[string]stateEntry `json:"packages"`
	Bins     []string              `json:"bins"`
}

type stateEntry struct {
	Version string `json:"version"`
	StoreID string `json:"store_id"`
}

var segRE = regexp.MustCompile(`^(@[A-Za-z0-9~._-]+/)?[A-Za-z0-9~._-]+$`)

// validKey checks a lock key so it cannot escape node_modules.
func validKey(key string) bool {
	if key == "" {
		return false
	}
	for _, part := range strings.Split(key, "/node_modules/") {
		if !segRE.MatchString(part) || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// Apply makes projectDir/node_modules match items exactly (for packages
// Kwik manages). Unchanged packages are left alone.
func Apply(projectDir string, items []Item) (*Report, error) {
	nm := filepath.Join(projectDir, "node_modules")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		return nil, err
	}
	old := readState(nm)
	rep := &Report{}

	sort.Slice(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	want := map[string]Item{}
	for _, it := range items {
		if !validKey(it.Key) {
			return nil, kerr.Wrap(kerr.ErrInvalidInput, "unsafe package path %q", it.Key)
		}
		want[it.Key] = it
	}

	// Remove packages Kwik placed earlier that are no longer wanted.
	var stale []string
	for k := range old.Packages {
		if _, ok := want[k]; !ok && validKey(k) {
			stale = append(stale, k)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(stale))) // children before parents
	for _, k := range stale {
		_ = os.RemoveAll(target(nm, k))
		pruneEmpty(nm, filepath.Dir(target(nm, k)))
		rep.Removed++
	}
	removeBins(nm, old.Bins)

	next := state{Version: 1, Packages: map[string]stateEntry{}}
	for _, it := range items {
		tgt := target(nm, it.Key)
		cur, known := old.Packages[it.Key]
		fi, statErr := os.Stat(tgt)
		if known && statErr == nil && fi.IsDir() && cur.StoreID == it.Artifact.Meta.StoreID && cur.Version == it.Artifact.Key.Version {
			rep.Unchanged++
		} else {
			if err := place(it.Artifact.Dir, tgt, rep); err != nil {
				return nil, err
			}
			rep.Installed++
		}
		next.Packages[it.Key] = stateEntry{Version: it.Artifact.Key.Version, StoreID: it.Artifact.Meta.StoreID}
	}

	bins, err := linkBins(nm, items)
	if err != nil {
		return nil, err
	}
	next.Bins = bins
	return rep, writeState(nm, next)
}

func target(nm, key string) string { return filepath.Join(nm, filepath.FromSlash(key)) }

// place builds the package into a sibling temp dir, then renames it into
// position, so a crash never leaves a half-written package behind.
func place(src, dst string, rep *Report) error {
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".kwik-tmp-")
	if err != nil {
		return err
	}
	if err := cloneTree(src, tmp, rep); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return nil
}

func cloneTree(src, dst string, rep *Report) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		if !d.Type().IsRegular() {
			return kerr.Wrap(kerr.ErrUnsafeArchive, "store contains a non-regular file %q", rel)
		}
		if err := os.Link(p, out); err == nil {
			rep.Linked++
			return nil
		}
		if err := copyFile(p, out); err != nil {
			return err
		}
		rep.Copied++
		return nil
	})
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if info.Mode().Perm()&0o111 != 0 {
		mode = 0o755
	}
	return os.WriteFile(dst, data, mode)
}

var goos = runtime.GOOS

const shimMarker = "REM kwik-shim"

// WindowsShim returns the .cmd launcher for a package bin. Windows cannot
// rely on symlinks (they need special privileges), so each bin gets a small
// batch file that runs the script with Node, like npm's own shims.
func WindowsShim(pkgName, relPath string) string {
	target := strings.ReplaceAll(pkgName, "/", `\`) + `\` + strings.ReplaceAll(relPath, "/", `\`)
	return "@ECHO off\r\n" + shimMarker + "\r\nSETLOCAL\r\nnode \"%~dp0\\..\\" + target + "\" %*\r\n"
}

func isShim(p string) bool {
	if !strings.HasSuffix(p, ".cmd") {
		return false
	}
	data, err := os.ReadFile(p)
	return err == nil && strings.Contains(string(data), shimMarker)
}

// linkBins creates node_modules/.bin symlinks next to each package group.
func linkBins(nm string, items []Item) ([]string, error) {
	var created []string
	for _, it := range items {
		bins := it.Artifact.Meta.Bin
		if len(bins) == 0 {
			continue
		}
		pkgName := it.Artifact.Key.Name
		holderNM := nm
		if i := strings.LastIndex(it.Key, "/node_modules/"); i >= 0 {
			holderNM = target(nm, it.Key[:i]+"/node_modules")
		}
		binDir := filepath.Join(holderNM, ".bin")
		names := make([]string, 0, len(bins))
		for n := range bins {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, name := range names {
			rel := bins[name]
			clean := path.Clean("/" + filepath.ToSlash(rel))[1:]
			if !segSafe(name) || clean == "" || strings.HasPrefix(clean, "..") || strings.Contains(rel, "\\") {
				continue
			}
			if err := os.MkdirAll(binDir, 0o755); err != nil {
				return nil, err
			}
			link := filepath.Join(binDir, name)
			if goos == "windows" {
				link += ".cmd"
			}
			_ = os.Remove(link)
			dest := filepath.Join("..", filepath.FromSlash(pkgName), filepath.FromSlash(clean))
			if goos == "windows" {
				if err := os.WriteFile(link, []byte(WindowsShim(pkgName, clean)), 0o755); err != nil {
					return nil, err
				}
			} else if err := os.Symlink(dest, link); err != nil {
				return nil, err
			}
			r, _ := filepath.Rel(nm, link)
			created = append(created, filepath.ToSlash(r))
		}
	}
	sort.Strings(created)
	return created, nil
}

func segSafe(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

func removeBins(nm string, bins []string) {
	for _, b := range bins {
		p := filepath.Join(nm, filepath.FromSlash(b))
		if r, err := filepath.Rel(nm, p); err != nil || strings.HasPrefix(r, "..") {
			continue
		}
		if fi, err := os.Lstat(p); err == nil && (fi.Mode()&os.ModeSymlink != 0 || isShim(p)) {
			_ = os.Remove(p)
		}
	}
}

// pruneEmpty removes now-empty node_modules directories left by nested packages.
func pruneEmpty(nm, dir string) {
	for dir != nm && strings.HasPrefix(dir, nm) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		if os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

func readState(nm string) state {
	s := state{Packages: map[string]stateEntry{}}
	data, err := os.ReadFile(filepath.Join(nm, StateFile))
	if err != nil {
		return s
	}
	var d state
	if json.Unmarshal(data, &d) != nil || d.Packages == nil {
		return s
	}
	return d
}

func writeState(nm string, s state) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(nm, StateFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(nm, StateFile))
}

// Installed lists what the state file says Kwik placed (for kwik list).
func Installed(projectDir string) (map[string]string, error) {
	nm := filepath.Join(projectDir, "node_modules")
	data, err := os.ReadFile(filepath.Join(nm, StateFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var d state
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for k, v := range d.Packages {
		out[k] = v.Version
	}
	return out, nil
}
