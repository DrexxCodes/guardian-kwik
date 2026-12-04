package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/drexx-technologies/kwik/internal/kerr"
)

// FilesystemPackageStore implements PackageStore on a directory.
type FilesystemPackageStore struct{ root string }

var _ PackageStore = (*FilesystemPackageStore)(nil)

// NewFilesystemPackageStore opens (creating if needed) a store at root.
func NewFilesystemPackageStore(root string) (*FilesystemPackageStore, error) {
	for _, d := range []string{root, filepath.Join(root, ".tmp"), filepath.Join(root, ".meta")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	return &FilesystemPackageStore{root: root}, nil
}

func (s *FilesystemPackageStore) dir(k Key) string {
	return filepath.Join(s.root, k.Ecosystem, filepath.FromSlash(k.Name), k.Version)
}

func (s *FilesystemPackageStore) metaPath(k Key) string {
	return filepath.Join(s.root, ".meta", k.Ecosystem, filepath.FromSlash(k.Name), k.Version+".json")
}

// Has implements PackageStore. A package counts only if content and metadata exist.
func (s *FilesystemPackageStore) Has(_ context.Context, k Key) (bool, error) {
	if err := k.Validate(); err != nil {
		return false, err
	}
	if _, err := os.Stat(s.metaPath(k)); err != nil {
		return false, nil
	}
	fi, err := os.Stat(s.dir(k))
	return err == nil && fi.IsDir(), nil
}

// Get implements PackageStore.
func (s *FilesystemPackageStore) Get(ctx context.Context, k Key) (PackageArtifact, error) {
	ok, err := s.Has(ctx, k)
	if err != nil {
		return PackageArtifact{}, err
	}
	if !ok {
		return PackageArtifact{}, kerr.Wrap(kerr.ErrNotInStore, "%s", k)
	}
	data, err := os.ReadFile(s.metaPath(k))
	if err != nil {
		return PackageArtifact{}, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return PackageArtifact{}, fmt.Errorf("corrupt store metadata for %s: %w", k, err)
	}
	return PackageArtifact{Key: k, Dir: s.dir(k), Meta: m}, nil
}

// Put implements PackageStore. Contents are made read-only. If the package
// already exists the staging directory is discarded and nothing changes.
func (s *FilesystemPackageStore) Put(ctx context.Context, a PackageArtifact) error {
	if err := a.Key.Validate(); err != nil {
		return err
	}
	if has, _ := s.Has(ctx, a.Key); has {
		return os.RemoveAll(a.Dir)
	}
	if err := makeReadOnly(a.Dir); err != nil {
		return err
	}
	dest := s.dir(a.Key)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	_ = removeAllWritable(dest) // stale content from an interrupted Put
	if err := os.Rename(a.Dir, dest); err != nil {
		if has, _ := s.Has(ctx, a.Key); has { // lost a race to an identical Put
			return removeAllWritable(a.Dir)
		}
		return err
	}
	meta, err := json.MarshalIndent(a.Meta, "", "  ")
	if err != nil {
		return err
	}
	mp := s.metaPath(a.Key)
	if err := os.MkdirAll(filepath.Dir(mp), 0o755); err != nil {
		return err
	}
	tmp := mp + ".tmp"
	if err := os.WriteFile(tmp, meta, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, mp)
}

// Remove implements PackageStore.
func (s *FilesystemPackageStore) Remove(_ context.Context, k Key) error {
	if err := k.Validate(); err != nil {
		return err
	}
	_ = os.Remove(s.metaPath(k))
	return removeAllWritable(s.dir(k))
}

// List implements PackageStore.
func (s *FilesystemPackageStore) List(ctx context.Context, eco string) ([]PackageArtifact, error) {
	base := filepath.Join(s.root, ".meta", eco)
	var out []PackageArtifact
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".json") {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		rel = filepath.ToSlash(strings.TrimSuffix(rel, ".json"))
		i := strings.LastIndex(rel, "/")
		if i < 0 {
			return nil
		}
		a, err := s.Get(ctx, Key{Ecosystem: eco, Name: rel[:i], Version: rel[i+1:]})
		if err == nil {
			out = append(out, a)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key.Name != out[j].Key.Name {
			return out[i].Key.Name < out[j].Key.Name
		}
		return out[i].Key.Version < out[j].Key.Version
	})
	return out, err
}

// Staging implements PackageStore.
func (s *FilesystemPackageStore) Staging() (string, error) {
	return os.MkdirTemp(filepath.Join(s.root, ".tmp"), "pkg-")
}

// makeReadOnly strips write permission from every file so a project cannot
// modify shared content in place. Directories stay writable so the store
// itself can still remove packages.
func makeReadOnly(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.Chmod(p, info.Mode().Perm()&^0o222)
	})
}

func removeAllWritable(dir string) error { return os.RemoveAll(dir) }

// TreeID computes the store_id: a SHA-256 over the sorted list of
// "path NUL exec-bit NUL file-hash" for every file in dir.
func TreeID(dir string) (id string, files int, size int64, err error) {
	h := sha256.New()
	var paths []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if !d.IsDir() {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return "", 0, 0, err
	}
	sort.Strings(paths)
	for _, p := range paths {
		rel, _ := filepath.Rel(dir, p)
		info, err := os.Stat(p)
		if err != nil {
			return "", 0, 0, err
		}
		fh, err := hashFile(p)
		if err != nil {
			return "", 0, 0, err
		}
		exec := 0
		if info.Mode().Perm()&0o111 != 0 {
			exec = 1
		}
		fmt.Fprintf(h, "%s\x00%d\x00%s\n", filepath.ToSlash(rel), exec, fh)
		files++
		size += info.Size()
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), files, size, nil
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := copyBuf(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
