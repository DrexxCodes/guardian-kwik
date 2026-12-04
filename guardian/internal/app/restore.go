package app

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/internal/safepath"
	"github.com/drexx-technologies/guardian/internal/snapshots"
	"github.com/drexx-technologies/guardian/internal/zipex"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// RestoreOptions control pull and restore.
type RestoreOptions struct {
	Project string // remote project reference
	Version string // "" or "latest" = newest
	Dir     string // destination directory (created if needed)
	Force   bool   // overwrite modified files without asking
	// Confirm is asked when local files would be overwritten. Nil means no.
	Confirm func(conflicts []string) (bool, error)
	// ServerConfig is written into a new project directory so it stays usable.
	Server string
}

// RestoreResult describes a restore.
type RestoreResult struct {
	Project   string   `json:"project"`
	Version   string   `json:"version"`
	Snapshot  string   `json:"snapshot"`
	Dir       string   `json:"dir"`
	Files     int      `json:"files"`
	Conflicts []string `json:"overwritten,omitempty"`
}

// Restore downloads a snapshot and installs it into opt.Dir.
//
// Safety: the archive hash is verified while downloading; it is extracted
// into a staging directory with the hardened extractor; the extracted tree
// is checked against the manifest file by file; only then are files moved
// into place. Locally modified files are never overwritten silently.
func (a *App) Restore(ctx context.Context, opt RestoreOptions, rep Reporter) (*RestoreResult, error) {
	var pc config.Project
	if root, p, err := a.Project(opt.Dir); err == nil && root == absPath(opt.Dir) {
		pc = p
	}
	if opt.Server != "" {
		pc.Server = opt.Server
	}
	conn, err := a.Connect(pc)
	if err != nil {
		return nil, err
	}
	snap, err := conn.Client.GetSnapshot(ctx, opt.Project, opt.Version)
	if err != nil {
		return nil, err
	}
	manifest, err := conn.Client.GetManifest(ctx, snap.ID)
	if err != nil {
		return nil, err
	}
	if err := checkManifest(manifest, snap.ManifestHash); err != nil {
		return nil, err
	}

	dest := absPath(opt.Dir)
	staging, err := newStaging(dest)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(staging)

	rep.Stage("Downloading snapshot...")
	archivePath := filepath.Join(staging, "archive.zip")
	if err := a.download(ctx, conn, snap, archivePath, rep); err != nil {
		return nil, err
	}
	rep.Stage("Verifying and extracting...")
	extracted := filepath.Join(staging, "tree")
	if _, err := zipex.Extract(archivePath, extracted, zipex.DefaultLimits()); err != nil {
		return nil, err
	}
	if err := verifyTree(extracted, manifest); err != nil {
		return nil, err
	}

	conflicts, err := findConflicts(dest, manifest)
	if err != nil {
		return nil, err
	}
	if len(conflicts) > 0 && !opt.Force {
		ok := false
		if opt.Confirm != nil {
			if ok, err = opt.Confirm(conflicts); err != nil {
				return nil, err
			}
		}
		if !ok {
			return nil, gerr.Wrap(gerr.ErrLocalModifications, "%d file(s) would be overwritten (use --force to override)", len(conflicts))
		}
	}
	if err := install(extracted, dest, manifest); err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(dest, config.StateDir, "project.yaml")); os.IsNotExist(err) {
		proj, perr := conn.Client.GetProject(ctx, snap.ProjectID)
		if perr == nil {
			_ = config.SaveProject(dest, config.Project{Name: proj.Name, ID: proj.ID, Server: opt.Server})
		}
	}
	return &RestoreResult{
		Project: opt.Project, Version: snap.Version, Snapshot: snap.ID, Dir: dest,
		Files: len(manifest.Files), Conflicts: conflicts,
	}, nil
}

func absPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

func newStaging(dest string) (string, error) {
	base := filepath.Join(dest, config.StateDir, "tmp")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(base, "restore-*")
}

func (a *App) download(ctx context.Context, conn *Conn, snap models.SnapshotResponse, path string, rep Reporter) error {
	rc, size, err := conn.Client.DownloadArchive(ctx, snap.ID)
	if err != nil {
		return err
	}
	defer rc.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if size <= 0 {
		size = snap.ArchiveSize
	}
	hw := hashing.NewWriter()
	src := &countingReader{r: rc, size: size, rep: rep, name: "download"}
	if _, err := io.Copy(io.MultiWriter(f, hw), src); err != nil {
		return err
	}
	if hw.Sum() != snap.ArchiveHash {
		return gerr.Wrap(gerr.ErrIntegrityMismatch, "downloaded archive hashes to %s, expected %s", hw.Sum(), snap.ArchiveHash)
	}
	return f.Sync()
}

func checkManifest(m models.Manifest, wantHash string) error {
	if err := snapshots.ValidateManifest(m); err != nil {
		return err
	}
	got, _, err := snapshots.HashManifest(m)
	if err != nil {
		return err
	}
	if got != wantHash {
		return gerr.Wrap(gerr.ErrIntegrityMismatch, "manifest hashes to %s, expected %s", got, wantHash)
	}
	return nil
}

// verifyTree checks the extracted tree holds exactly the manifest's files.
func verifyTree(dir string, m models.Manifest) error {
	want := make(map[string]models.FileEntry, len(m.Files))
	for _, f := range m.Files {
		want[f.Path] = f
	}
	seen := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		entry, ok := want[rel]
		if !ok {
			return gerr.Wrap(gerr.ErrIntegrityMismatch, "archive contains %q which is not in the manifest", rel)
		}
		h, size, err := hashing.File(p)
		if err != nil {
			return err
		}
		if h != entry.Hash || size != entry.Size {
			return gerr.Wrap(gerr.ErrIntegrityMismatch, "%s does not match the manifest", rel)
		}
		seen++
		return nil
	})
	if err != nil {
		return err
	}
	if seen != len(want) {
		return gerr.Wrap(gerr.ErrIntegrityMismatch, "archive is missing %d file(s) listed in the manifest", len(want)-seen)
	}
	return nil
}

// findConflicts lists existing local files that differ from the snapshot.
func findConflicts(dest string, m models.Manifest) ([]string, error) {
	var out []string
	for _, f := range m.Files {
		target, err := safepath.Join(dest, f.Path)
		if err != nil {
			return nil, err
		}
		fi, err := os.Lstat(target)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if fi.IsDir() {
			return nil, gerr.Wrap(gerr.ErrLocalModifications, "%s is a directory locally but a file in the snapshot", f.Path)
		}
		if !fi.Mode().IsRegular() {
			out = append(out, f.Path)
			continue
		}
		h, _, err := hashing.File(target)
		if err != nil {
			return nil, err
		}
		if h != f.Hash {
			out = append(out, f.Path)
		}
	}
	sort.Strings(out)
	return out, nil
}

func install(from, dest string, m models.Manifest) error {
	for _, f := range m.Files {
		src := filepath.Join(from, filepath.FromSlash(f.Path))
		target, err := safepath.Join(dest, f.Path)
		if err != nil {
			return err
		}
		parent := filepath.Dir(target)
		if err := safepath.EnsureNoSymlinks(dest, parent); err != nil {
			return err
		}
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
		if err := safepath.EnsureNoSymlinks(dest, parent); err != nil {
			return err
		}
		if fi, err := os.Lstat(target); err == nil && !fi.Mode().IsDir() {
			if err := os.Remove(target); err != nil {
				return err
			}
		}
		if err := os.Rename(src, target); err != nil {
			return err
		}
	}
	return nil
}

// LocalChanges counts files that differ between the working tree and a manifest.
func LocalChanges(ctx context.Context, root string, m models.Manifest) (added, modified, removed int, err error) {
	matcher, err := snapshots.LoadMatcher(root)
	if err != nil {
		return 0, 0, 0, err
	}
	res, err := snapshots.Scan(ctx, root, snapshots.ScanOptions{Matcher: matcher})
	if err != nil {
		return 0, 0, 0, err
	}
	want := make(map[string]string, len(m.Files))
	for _, f := range m.Files {
		want[f.Path] = f.Hash
	}
	for _, f := range res.Files {
		h, ok := want[f.Entry.Path]
		switch {
		case !ok:
			added++
		case h != f.Entry.Hash:
			modified++
		}
		delete(want, f.Entry.Path)
	}
	return added, modified, len(want), nil
}
