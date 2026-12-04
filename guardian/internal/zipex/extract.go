package zipex

import (
	"archive/zip"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/drexx-technologies/guardian/internal/safepath"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Limits bound extraction to defend against archive bombs.
type Limits struct {
	MaxFiles      int
	MaxTotalBytes int64
}

// DefaultLimits are generous for source trees yet stop runaway archives.
func DefaultLimits() Limits {
	return Limits{MaxFiles: 500_000, MaxTotalBytes: 16 << 30}
}

// Extract safely unpacks archivePath into destDir and returns the relative
// paths of the regular files written.
//
// Every entry is validated before anything is written. Absolute paths,
// "..", backslashes, symlinks, devices, FIFOs and duplicate names are
// rejected with ErrUnsafeArchive. Permission bits are masked to 0777 (no
// setuid/setgid/sticky) and forced to include owner read/write.
func Extract(archivePath, destDir string, lim Limits) ([]string, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, gerr.Wrap(gerr.ErrUnsafeArchive, "cannot open archive: %v", err)
	}
	defer zr.Close()

	dest, err := filepath.Abs(destDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	if lim.MaxFiles == 0 && lim.MaxTotalBytes == 0 {
		lim = DefaultLimits()
	}

	files, err := validate(zr.File, lim)
	if err != nil {
		return nil, err
	}
	written := make([]string, 0, len(files))
	for _, pf := range files {
		if err := writeEntry(dest, pf); err != nil {
			return written, err
		}
		written = append(written, pf.name)
	}
	return written, nil
}

type planned struct {
	name string
	file *zip.File
}

func validate(entries []*zip.File, lim Limits) ([]planned, error) {
	seen := make(map[string]bool, len(entries))
	var out []planned
	var total uint64
	for _, f := range entries {
		name, err := safepath.Rel(f.Name)
		if err != nil {
			return nil, err
		}
		mode := f.Mode()
		if mode&fs.ModeSymlink != 0 {
			return nil, gerr.Wrap(gerr.ErrUnsafeArchive, "%q is a symlink", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if !mode.IsRegular() {
			return nil, gerr.Wrap(gerr.ErrUnsafeArchive, "%q is not a regular file", f.Name)
		}
		if seen[name] {
			return nil, gerr.Wrap(gerr.ErrUnsafeArchive, "duplicate entry %q", f.Name)
		}
		seen[name] = true
		total += f.UncompressedSize64
		if lim.MaxFiles > 0 && len(seen) > lim.MaxFiles {
			return nil, gerr.Wrap(gerr.ErrUnsafeArchive, "too many files (limit %d)", lim.MaxFiles)
		}
		if lim.MaxTotalBytes > 0 && total > uint64(lim.MaxTotalBytes) {
			return nil, gerr.Wrap(gerr.ErrUnsafeArchive, "archive exceeds size limit")
		}
		out = append(out, planned{name: name, file: f})
	}
	return out, nil
}

func writeEntry(dest string, pf planned) error {
	target, err := safepath.Join(dest, pf.name)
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
	if fi, err := os.Lstat(target); err == nil && !fi.Mode().IsRegular() {
		return gerr.Wrap(gerr.ErrUnsafeArchive, "%q exists and is not a regular file", pf.name)
	}

	rc, err := pf.file.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	tmp, err := os.CreateTemp(parent, ".gdrn-extract-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	declared := int64(pf.file.UncompressedSize64)
	n, err := io.Copy(tmp, io.LimitReader(rc, declared+1))
	if err != nil {
		tmp.Close()
		return err
	}
	if n != declared {
		tmp.Close()
		return gerr.Wrap(gerr.ErrUnsafeArchive, "%q size does not match its header", pf.name)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	perm := (pf.file.Mode().Perm() & 0o777) | 0o600
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	return os.Rename(tmpName, target)
}
