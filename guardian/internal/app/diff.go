package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/drexx-technologies/guardian/internal/snapshots"
	"github.com/drexx-technologies/guardian/internal/zipex"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// FileChange is one file that differs from the compared snapshot. Size is the
// size of the working-tree file, or of the snapshot's copy for removed files.
type FileChange struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// changeSet is the difference between the working tree and a manifest.
type changeSet struct {
	Added, Modified, Removed []FileChange
	withheld                 []string
	upload                   []snapshots.ScanFile // added and modified files, sorted by path
}

// diffManifest scans root (same ignore rules and secret guard as a snapshot)
// and compares every file's hash with the manifest. Nothing is read from the
// server and nothing is written.
func diffManifest(ctx context.Context, root string, m models.Manifest) (*changeSet, error) {
	matcher, err := snapshots.LoadMatcher(root)
	if err != nil {
		return nil, err
	}
	res, err := snapshots.Scan(ctx, root, snapshots.ScanOptions{Matcher: matcher})
	if err != nil {
		return nil, err
	}
	want := make(map[string]models.FileEntry, len(m.Files))
	for _, f := range m.Files {
		want[f.Path] = f
	}
	cs := &changeSet{
		Added: []FileChange{}, Modified: []FileChange{}, Removed: []FileChange{},
		withheld: res.Withheld,
	}
	for _, f := range res.Files {
		old, ok := want[f.Entry.Path]
		switch {
		case !ok:
			cs.Added = append(cs.Added, FileChange{Path: f.Entry.Path, Size: f.Entry.Size})
			cs.upload = append(cs.upload, f)
		case old.Hash != f.Entry.Hash:
			cs.Modified = append(cs.Modified, FileChange{Path: f.Entry.Path, Size: f.Entry.Size})
			cs.upload = append(cs.upload, f)
		}
		delete(want, f.Entry.Path)
	}
	for _, f := range want {
		cs.Removed = append(cs.Removed, FileChange{Path: f.Path, Size: f.Size})
	}
	for _, l := range [][]FileChange{cs.Added, cs.Modified, cs.Removed} {
		sort.Slice(l, func(i, j int) bool { return l[i].Path < l[j].Path })
	}
	sort.Slice(cs.upload, func(i, j int) bool { return cs.upload[i].Entry.Path < cs.upload[j].Entry.Path })
	return cs, nil
}

// dropFile removes the file at abs (if it is part of the change set) so that a
// previous zip written into the project is never zipped into itself.
func (cs *changeSet) dropFile(abs string) {
	target, err := os.Stat(abs)
	if err != nil {
		return
	}
	drop := map[string]bool{}
	kept := cs.upload[:0]
	for _, f := range cs.upload {
		if fi, err := os.Stat(f.Abs); err == nil && os.SameFile(fi, target) {
			drop[f.Entry.Path] = true
			continue
		}
		kept = append(kept, f)
	}
	cs.upload = kept
	if len(drop) == 0 {
		return
	}
	filter := func(l []FileChange) []FileChange {
		out := l[:0]
		for _, c := range l {
			if !drop[c.Path] {
				out = append(out, c)
			}
		}
		return out
	}
	cs.Added, cs.Modified = filter(cs.Added), filter(cs.Modified)
}

// DiffOptions control a diff.
type DiffOptions struct {
	Version string // snapshot to compare with; empty = latest
	ZipPath string // if set, write added and modified files to this zip
	Force   bool   // overwrite ZipPath if it already exists
}

// DiffZip describes the zip written by a diff.
type DiffZip struct {
	Path  string `json:"path"`
	Files int    `json:"files"`
	Size  int64  `json:"size"`
	// InsideProject is true when the zip sits in the project folder where the
	// next scan would pick it up as a new file.
	InsideProject bool `json:"inside_project,omitempty"`
}

// DiffResult is the output of `gdrn diff`.
type DiffResult struct {
	Project  string       `json:"project"`
	Against  string       `json:"against"`
	Added    []FileChange `json:"added"`
	Modified []FileChange `json:"modified"`
	Removed  []FileChange `json:"removed"`
	Withheld []string     `json:"withheld,omitempty"`
	Zip      *DiffZip     `json:"zip,omitempty"`
}

// Total is the number of changed files.
func (r *DiffResult) Total() int { return len(r.Added) + len(r.Modified) + len(r.Removed) }

// Diff lists the files that changed in the working tree since a snapshot
// (the latest by default) and can zip the added and modified ones. Removed
// files are reported but cannot be zipped. Files withheld by the secret guard
// are never listed or zipped, and there is deliberately no override.
func (a *App) Diff(ctx context.Context, dir string, opt DiffOptions) (*DiffResult, error) {
	root, pc, err := a.Project(dir)
	if err != nil {
		return nil, err
	}
	var target string
	if opt.ZipPath != "" {
		if target, err = resolveZipTarget(dir, opt); err != nil {
			return nil, err
		}
	}
	conn, err := a.Connect(pc)
	if err != nil {
		return nil, err
	}
	version := opt.Version
	if version == "" {
		version = "latest"
	}
	snap, err := conn.Client.GetSnapshot(ctx, pc.RemoteRef(), version)
	switch {
	case errors.Is(err, gerr.ErrProjectNotFound):
		return nil, gerr.Wrap(gerr.ErrProjectNotFound, "%q is not on the server yet; run `gdrn push` first", pc.Name)
	case errors.Is(err, gerr.ErrSnapshotNotFound) && opt.Version == "":
		return nil, gerr.Wrap(gerr.ErrSnapshotNotFound, "this project has no snapshots yet; run `gdrn push` first")
	case errors.Is(err, gerr.ErrSnapshotNotFound):
		return nil, gerr.Wrap(gerr.ErrSnapshotNotFound, "version %q does not exist; run `gdrn snapshots list`", opt.Version)
	case err != nil:
		return nil, err
	}
	m, err := conn.Client.GetManifest(ctx, snap.ID)
	if err != nil {
		return nil, err
	}
	cs, err := diffManifest(ctx, root, m)
	if err != nil {
		return nil, err
	}
	if target != "" {
		cs.dropFile(target)
	}
	res := &DiffResult{
		Project: pc.Name, Against: snap.Version,
		Added: cs.Added, Modified: cs.Modified, Removed: cs.Removed, Withheld: cs.withheld,
	}
	if target != "" && len(cs.upload) > 0 {
		if res.Zip, err = writeDiffZip(root, target, cs.upload); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// resolveZipTarget makes the zip path absolute and refuses to clobber a file.
func resolveZipTarget(dir string, opt DiffOptions) (string, error) {
	target := opt.ZipPath
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	target = filepath.Clean(target)
	fi, err := os.Stat(target)
	switch {
	case err == nil && fi.IsDir():
		return "", gerr.Wrap(gerr.ErrInvalidInput, "%s is a folder; give a file name such as changes.zip", target)
	case err == nil && !opt.Force:
		return "", gerr.Wrap(gerr.ErrInvalidInput, "%s already exists (use --force to overwrite)", target)
	}
	return target, nil
}

// writeDiffZip streams files into target atomically. Each file is re-hashed
// while it is archived, so a file edited mid-way aborts instead of producing
// a zip that does not match the diff.
func writeDiffZip(root, target string, files []snapshots.ScanFile) (*DiffZip, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".gdrn-diff-*.zip")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	entries := make([]zipex.Entry, len(files))
	for i, f := range files {
		entries[i] = zipex.Entry{Name: f.Entry.Path, AbsPath: f.Abs, Mode: f.Entry.Mode, Hash: f.Entry.Hash}
	}
	if err := zipex.Create(tmp, entries); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	_ = os.Chmod(tmp.Name(), 0o644)
	if err := os.Rename(tmp.Name(), target); err != nil {
		return nil, err
	}
	fi, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	return &DiffZip{Path: target, Files: len(files), Size: fi.Size(), InsideProject: zipInScanPath(root, target)}, nil
}

// zipInScanPath reports whether the next scan of root would see target.
func zipInScanPath(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	rel = filepath.ToSlash(rel)
	if rel == snapshots.StateDir || strings.HasPrefix(rel, snapshots.StateDir+"/") {
		return false
	}
	if m, err := snapshots.LoadMatcher(root); err == nil && m.Ignored(rel, false) {
		return false
	}
	return true
}
