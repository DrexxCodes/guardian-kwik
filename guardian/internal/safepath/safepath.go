// Package safepath validates paths that come from untrusted sources
// (archives and manifests) before they touch the filesystem.
package safepath

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Rel validates a slash-separated relative path and returns it cleaned.
// It rejects empty names, absolute paths, drive letters, backslashes, NUL
// bytes, "." or ".." segments and empty segments.
func Rel(name string) (string, error) {
	if name == "" {
		return "", unsafe("empty path")
	}
	if strings.ContainsRune(name, 0) {
		return "", unsafe("path contains NUL byte")
	}
	if strings.Contains(name, "\\") {
		return "", unsafe("path %q contains a backslash", name)
	}
	if strings.HasPrefix(name, "/") {
		return "", unsafe("path %q is absolute", name)
	}
	if len(name) >= 2 && name[1] == ':' {
		return "", unsafe("path %q has a drive letter", name)
	}
	trimmed := strings.TrimSuffix(name, "/")
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", unsafe("path %q has an invalid segment", name)
		}
	}
	if path.Clean(trimmed) != trimmed {
		return "", unsafe("path %q is not normalized", name)
	}
	return trimmed, nil
}

// Join joins a validated relative path under root and verifies the result
// is still inside root.
func Join(root, rel string) (string, error) {
	clean, err := Rel(rel)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, filepath.FromSlash(clean))
	r, err := filepath.Rel(root, target)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", unsafe("path %q escapes the destination", rel)
	}
	return target, nil
}

// EnsureNoSymlinks verifies that every existing component between root and
// dir (inclusive) is a real directory and not a symlink.
func EnsureNoSymlinks(root, dir string) error {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return unsafe("%q is outside %q", dir, root)
	}
	if rel == "." {
		return nil
	}
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return unsafe("%q is a symlink", cur)
		}
		if !fi.IsDir() {
			return unsafe("%q is not a directory", cur)
		}
	}
	return nil
}

func unsafe(format string, args ...any) error {
	return gerr.Wrap(gerr.ErrUnsafeArchive, format, args...)
}
