package snapshots

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/drexx-technologies/guardian/internal/ignore"
	"github.com/drexx-technologies/guardian/pkg/hashing"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// ScanOptions control a project scan.
type ScanOptions struct {
	// Matcher holds ignore rules; nil means the built-in defaults.
	Matcher *ignore.Matcher
	// IncludeSecrets disables the secret guard (explicit override).
	IncludeSecrets bool
}

// ScanFile is one file selected for a snapshot.
type ScanFile struct {
	Entry models.FileEntry
	Abs   string
}

// ScanResult is the outcome of walking a project.
type ScanResult struct {
	Files           []ScanFile
	Ignored         int      // files excluded by ignore rules (including inside ignored dirs)
	Withheld        []string // sensitive files held back by the secret guard
	SecretsIncluded []string // sensitive files included by explicit override
	Skipped         []string // symlinks and other non-regular files
}

// LoadMatcher reads <root>/.guardianignore, falling back to defaults.
func LoadMatcher(root string) (*ignore.Matcher, error) {
	f, err := os.Open(filepath.Join(root, ".guardianignore"))
	if os.IsNotExist(err) {
		return ignore.Default(), nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ignore.Parse(f)
}

// Scan walks root, applies ignore rules and the secret guard, and hashes
// every selected file incrementally (no file is held in memory). Symlinks
// are never followed.
func Scan(ctx context.Context, root string, opt ScanOptions) (*ScanResult, error) {
	m := opt.Matcher
	if m == nil {
		m = ignore.Default()
	}
	res := &ScanResult{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		if d.IsDir() {
			if rel == StateDir {
				return filepath.SkipDir
			}
			if m.Ignored(rel, true) {
				res.Ignored += countFiles(p)
				return filepath.SkipDir
			}
			return nil
		}
		if m.Ignored(rel, false) {
			res.Ignored++
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			res.Skipped = append(res.Skipped, rel)
			return nil
		}
		if ignore.IsSensitive(rel) {
			if !opt.IncludeSecrets {
				res.Withheld = append(res.Withheld, rel)
				return nil
			}
			res.SecretsIncluded = append(res.SecretsIncluded, rel)
		}
		hash, size, err := hashing.File(p)
		if err != nil {
			return err
		}
		res.Files = append(res.Files, ScanFile{
			Abs:   p,
			Entry: models.FileEntry{Path: rel, Hash: hash, Size: size, Mode: uint32(info.Mode().Perm())},
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func countFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}
