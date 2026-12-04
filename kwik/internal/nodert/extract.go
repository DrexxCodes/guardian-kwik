package nodert

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/drexx-technologies/kwik/internal/kerr"
)

const (
	maxFiles = 200_000
	maxBytes = 3 << 30
)

func unsafe(format string, args ...any) error {
	return kerr.Wrap(kerr.ErrUnsafeArchive, format, args...)
}

// cleanRel strips the top-level folder and validates the remainder.
func cleanRel(name string) (string, bool, error) {
	if strings.ContainsRune(name, 0) || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") {
		return "", false, unsafe("bad entry name %q", name)
	}
	parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
	if len(parts) < 2 {
		return "", false, nil
	}
	for _, p := range parts[1:] {
		if p == "" || p == "." || p == ".." {
			return "", false, unsafe("bad entry name %q", name)
		}
	}
	rel := path.Join(parts[1:]...)
	if len(rel) >= 2 && rel[1] == ':' {
		return "", false, unsafe("bad entry name %q", name)
	}
	return rel, true, nil
}

// noSymlinkParents rejects writing through a symlinked directory.
func noSymlinkParents(dest, rel string) error {
	cur := dest
	parts := strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/")
	for _, p := range parts {
		if p == "." || p == "" {
			continue
		}
		cur = filepath.Join(cur, p)
		if fi, err := os.Lstat(cur); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			return unsafe("entry %q passes through a symlink", rel)
		}
	}
	return nil
}

func extractTarGz(r io.Reader, dest string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return unsafe("not a gzip archive: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	files, total := 0, int64(0)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return unsafe("corrupt tar: %v", err)
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		rel, ok, err := cleanRel(hdr.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if err := noSymlinkParents(dest, rel); err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// Node ships npm/npx as relative symlinks. Allow only targets that stay inside the runtime.
			if hdr.Linkname == "" || path.IsAbs(hdr.Linkname) || strings.ContainsAny(hdr.Linkname, "\x00\\") {
				return unsafe("symlink %q has an unsafe target", hdr.Name)
			}
			resolved := path.Join(path.Dir(rel), hdr.Linkname)
			if resolved == ".." || strings.HasPrefix(resolved, "../") {
				return unsafe("symlink %q escapes the runtime", hdr.Name)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		case tar.TypeReg:
			files++
			total += hdr.Size
			if files > maxFiles || total > maxBytes {
				return unsafe("runtime exceeds extraction limits")
			}
			if err := writeFile(target, tr, hdr.Size, hdr.Mode&0o111 != 0); err != nil {
				return err
			}
		default:
			return unsafe("entry %q has unsupported type %q", hdr.Name, string(hdr.Typeflag))
		}
	}
}

func extractZip(ra io.ReaderAt, size int64, dest string) error {
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return unsafe("not a zip archive: %v", err)
	}
	files, total := 0, int64(0)
	for _, f := range zr.File {
		rel, ok, err := cleanRel(f.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 || (!f.Mode().IsRegular() && !f.FileInfo().IsDir()) {
			return unsafe("entry %q is not a regular file", f.Name)
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if err := noSymlinkParents(dest, rel); err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		files++
		total += int64(f.UncompressedSize64)
		if files > maxFiles || total > maxBytes {
			return unsafe("runtime exceeds extraction limits")
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFile(target, rc, int64(f.UncompressedSize64), f.Mode()&0o111 != 0)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func writeFile(target string, src io.Reader, size int64, exec bool) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if exec {
		mode = 0o755
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		if os.IsExist(err) {
			return unsafe("duplicate entry %q", target)
		}
		return err
	}
	n, err := io.Copy(f, io.LimitReader(src, size+1))
	cerr := f.Close()
	if err != nil {
		return err
	}
	if n != size {
		return unsafe("entry size mismatch")
	}
	if cerr != nil {
		return cerr
	}
	return os.Chmod(target, mode)
}
