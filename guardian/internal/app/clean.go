package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/drexx-technologies/guardian/internal/snapshots"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// staleTempAge is how old a leftover in .guardian/tmp must be before clean
// touches it. Younger ones may belong to a push or pull that is still running.
const staleTempAge = time.Hour

// CleanOptions control gdrn clean.
type CleanOptions struct {
	Keep       int           // keep this many of the newest local snapshot archives
	DryRun     bool          // only report what would be removed
	StaleAfter time.Duration // age of leftover temp files to remove; 0 = one hour
}

// CleanItem is one thing clean removes (or would remove).
type CleanItem struct {
	Kind     string    `json:"kind"` // "archive" or "temp"
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	path     string
}

// CleanResult describes a clean. Items are what was removed, or with DryRun
// what would be. Bytes is their total size.
type CleanResult struct {
	Project string      `json:"project"`
	DryRun  bool        `json:"dry_run"`
	Items   []CleanItem `json:"items"`
	Kept    int         `json:"kept"`   // archives kept because of --keep
	Recent  int         `json:"recent"` // temp files left alone because they are too new
	Bytes   int64       `json:"bytes"`
	Failed  []string    `json:"failed,omitempty"`
}

// Archives and Temps count the items of each kind.
func (r *CleanResult) Archives() (n int, bytes int64) { return r.count("archive") }

// Temps counts the leftover temp items.
func (r *CleanResult) Temps() (n int, bytes int64) { return r.count("temp") }

func (r *CleanResult) count(kind string) (n int, bytes int64) {
	for _, it := range r.Items {
		if it.Kind == kind {
			n++
			bytes += it.Size
		}
	}
	return
}

// Clean removes local files Guardian can rebuild: the snapshot archives that
// push and snapshot leave in .guardian/snapshots, and leftovers of crashed
// operations in .guardian/tmp. Your project files, .guardian/project.yaml, and
// everything on the server are never touched; the next push rebuilds what it
// needs. Symbolic links are skipped, and nothing outside .guardian is removed.
func (a *App) Clean(dir string, opt CleanOptions) (*CleanResult, error) {
	root, pc, err := a.Project(dir)
	if err != nil {
		return nil, err
	}
	if opt.Keep < 0 {
		return nil, gerr.Wrap(gerr.ErrInvalidInput, "--keep must be 0 or more")
	}
	stale := opt.StaleAfter
	if stale <= 0 {
		stale = staleTempAge
	}
	res := &CleanResult{Project: pc.Name, DryRun: opt.DryRun, Items: []CleanItem{}}
	state := filepath.Join(root, snapshots.StateDir)

	snapDir := filepath.Join(state, "snapshots")
	archives := listEntries(snapDir, "archive", true)
	sort.SliceStable(archives, func(i, j int) bool { return archives[i].Modified.After(archives[j].Modified) })
	for i, it := range archives {
		if i < opt.Keep {
			res.Kept++
			continue
		}
		res.Items = append(res.Items, it)
	}

	now := a.Now()
	for _, it := range listEntries(filepath.Join(state, "tmp"), "temp", false) {
		if now.Sub(it.Modified) < stale {
			res.Recent++
			continue
		}
		res.Items = append(res.Items, it)
	}

	for _, it := range res.Items {
		res.Bytes += it.Size
	}
	if opt.DryRun {
		return res, nil
	}
	removed := res.Items[:0:0]
	res.Bytes = 0
	for _, it := range res.Items {
		base := snapDir
		if it.Kind == "temp" {
			base = filepath.Join(state, "tmp")
		}
		if err := removeInside(base, it.path); err != nil {
			res.Failed = append(res.Failed, it.Name+": "+err.Error())
			continue
		}
		removed = append(removed, it)
		res.Bytes += it.Size
	}
	res.Items = removed
	return res, nil
}

// listEntries returns the direct children of dir with their size and newest
// modification time. Symbolic links and, if dirsOnly, plain files are skipped.
func listEntries(dir, kind string, dirsOnly bool) []CleanItem {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []CleanItem
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		fi, err := os.Lstat(p)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if dirsOnly && !fi.IsDir() {
			continue
		}
		size, mod := treeStats(p, fi)
		name := e.Name()
		if kind == "archive" && len(name) > 12 {
			name = name[:12]
		}
		out = append(out, CleanItem{Kind: kind, Name: name, Size: size, Modified: mod, path: p})
	}
	return out
}

// treeStats sums regular file sizes under p and finds the newest mtime,
// without following symbolic links.
func treeStats(p string, root fs.FileInfo) (size int64, mod time.Time) {
	mod = root.ModTime()
	if !root.IsDir() {
		return root.Size(), mod
	}
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			if fi.ModTime().After(mod) {
				mod = fi.ModTime()
			}
			if fi.Mode().IsRegular() {
				size += fi.Size()
			}
		}
		return nil
	})
	return size, mod
}

// removeInside deletes target only if it is a direct child of base and not a
// symbolic link, so a stray or malicious entry can never reach outside it.
func removeInside(base, target string) error {
	rel, err := filepath.Rel(base, target)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || strings.ContainsRune(rel, filepath.Separator) {
		return gerr.Wrap(gerr.ErrInvalidInput, "refusing to remove %s", target)
	}
	fi, err := os.Lstat(target)
	if err != nil {
		return nil // already gone
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return gerr.Wrap(gerr.ErrInvalidInput, "refusing to remove symbolic link %s", target)
	}
	return os.RemoveAll(target)
}
