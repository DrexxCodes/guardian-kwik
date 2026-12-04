package snapshots

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/drexx-technologies/guardian/internal/zipex"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// LocalSnapshot is a snapshot stored under <project>/.guardian/snapshots.
type LocalSnapshot struct {
	ManifestHash string    `json:"manifest_hash"`
	ArchiveHash  string    `json:"archive_hash"`
	ArchiveSize  int64     `json:"archive_size"`
	Size         int64     `json:"size"`
	FileCount    int       `json:"file_count"`
	CreatedAt    time.Time `json:"created_at"`

	// Fields below describe the scan that produced it and are not persisted.
	Manifest        models.Manifest `json:"-"`
	ArchivePath     string          `json:"-"`
	Ignored         int             `json:"-"`
	Withheld        []string        `json:"-"`
	SecretsIncluded []string        `json:"-"`
	Reused          bool            `json:"-"`
}

// BuildOptions control snapshot creation.
type BuildOptions struct {
	IncludeSecrets bool
}

// Builder creates local snapshots. Building is idempotent: an unchanged
// project yields the same manifest hash and reuses the stored archive.
type Builder struct{ now func() time.Time }

// NewBuilder returns a Builder.
func NewBuilder() *Builder { return &Builder{now: time.Now} }

// Build snapshots the project at root.
func (b *Builder) Build(ctx context.Context, root string, opt BuildOptions) (*LocalSnapshot, error) {
	matcher, err := LoadMatcher(root)
	if err != nil {
		return nil, err
	}
	res, err := Scan(ctx, root, ScanOptions{Matcher: matcher, IncludeSecrets: opt.IncludeSecrets})
	if err != nil {
		return nil, err
	}
	if len(res.Files) == 0 {
		return nil, gerr.Wrap(gerr.ErrInvalidInput, "no files to snapshot (everything is ignored or the project is empty)")
	}
	entries := make([]models.FileEntry, len(res.Files))
	for i, f := range res.Files {
		entries[i] = f.Entry
	}
	manifest := NewManifest(entries)
	mhash, canon, err := HashManifest(manifest)
	if err != nil {
		return nil, err
	}
	snap := &LocalSnapshot{
		ManifestHash: mhash, Size: TotalSize(manifest), FileCount: len(manifest.Files),
		CreatedAt: b.now().UTC(), Manifest: manifest,
		Ignored: res.Ignored, Withheld: res.Withheld, SecretsIncluded: res.SecretsIncluded,
	}

	dir := filepath.Join(root, StateDir, "snapshots", strings.TrimPrefix(mhash, hashing.Prefix))
	if prev, ok := readMeta(dir); ok {
		snap.ArchiveHash, snap.ArchiveSize, snap.CreatedAt = prev.ArchiveHash, prev.ArchiveSize, prev.CreatedAt
		snap.ArchivePath, snap.Reused = filepath.Join(dir, "archive.zip"), true
		return snap, nil
	}
	if err := b.writeArchive(ctx, root, dir, res, snap, canon); err != nil {
		return nil, err
	}
	return snap, nil
}

func (b *Builder) writeArchive(ctx context.Context, root, dir string, res *ScanResult, snap *LocalSnapshot, canon []byte) error {
	tmpDir := filepath.Join(root, StateDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(tmpDir, "archive-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	files := make([]ScanFile, len(res.Files))
	copy(files, res.Files)
	sort.Slice(files, func(i, j int) bool { return files[i].Entry.Path < files[j].Entry.Path })
	zentries := make([]zipex.Entry, len(files))
	for i, f := range files {
		zentries[i] = zipex.Entry{Name: f.Entry.Path, AbsPath: f.Abs, Mode: f.Entry.Mode, Hash: f.Entry.Hash}
	}

	hw := hashing.NewWriter()
	if err := zipex.Create(io.MultiWriter(tmp, hw), zentries); err != nil {
		tmp.Close()
		return err
	}
	if err := ctx.Err(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	snap.ArchiveHash, snap.ArchiveSize = hw.Sum(), hw.Size()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	archivePath := filepath.Join(dir, "archive.zip")
	if err := os.Rename(tmp.Name(), archivePath); err != nil {
		return err
	}
	snap.ArchivePath = archivePath
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), canon, 0o644); err != nil {
		return err
	}
	meta, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	// meta.json is written last: its presence marks the snapshot complete.
	return os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o644)
}

func readMeta(dir string) (LocalSnapshot, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return LocalSnapshot{}, false
	}
	var m LocalSnapshot
	if json.Unmarshal(data, &m) != nil {
		return LocalSnapshot{}, false
	}
	if _, err := os.Stat(filepath.Join(dir, "archive.zip")); err != nil {
		return LocalSnapshot{}, false
	}
	return m, true
}
