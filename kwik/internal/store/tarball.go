package store

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"hash"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/drexx-technologies/kwik/internal/kerr"
)

func copyBuf(w io.Writer, r io.Reader) (int64, error) { return io.Copy(w, r) }

// ExtractLimits bound tarball extraction against archive bombs.
type ExtractLimits struct {
	MaxFiles int
	MaxBytes int64
}

// DefaultExtractLimits suit even very large packages.
func DefaultExtractLimits() ExtractLimits {
	return ExtractLimits{MaxFiles: 100_000, MaxBytes: 2 << 30}
}

// ExtractTarball safely unpacks an npm .tgz into dest. npm tarballs wrap
// content in one top-level directory (usually "package/"), which is stripped.
//
// Rejected with ErrUnsafeArchive: absolute paths, "..", backslashes, NUL,
// symlinks, hard links, devices, FIFOs, duplicate files, and archives over
// the limits. Modes are normalized to 0644 or 0755.
func ExtractTarball(r io.Reader, dest string, lim ExtractLimits) (int, int64, error) {
	if lim.MaxFiles == 0 && lim.MaxBytes == 0 {
		lim = DefaultExtractLimits()
	}
	gz, err := gzip.NewReader(r)
	if err != nil {
		return 0, 0, kerr.Wrap(kerr.ErrUnsafeArchive, "not a gzip archive: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	files, total := 0, int64(0)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return files, total, nil
		}
		if err != nil {
			return files, total, kerr.Wrap(kerr.ErrUnsafeArchive, "corrupt tar: %v", err)
		}
		switch hdr.Typeflag {
		case tar.TypeXGlobalHeader:
			continue
		case tar.TypeDir:
			if rel, ok, err := stripTop(hdr.Name); err != nil {
				return files, total, err
			} else if ok {
				if err := os.MkdirAll(filepath.Join(dest, filepath.FromSlash(rel)), 0o755); err != nil {
					return files, total, err
				}
			}
			continue
		case tar.TypeReg:
		default:
			return files, total, kerr.Wrap(kerr.ErrUnsafeArchive, "entry %q has unsupported type %q", hdr.Name, string(hdr.Typeflag))
		}
		rel, ok, err := stripTop(hdr.Name)
		if err != nil {
			return files, total, err
		}
		if !ok {
			continue
		}
		files++
		total += hdr.Size
		if (lim.MaxFiles > 0 && files > lim.MaxFiles) || (lim.MaxBytes > 0 && total > lim.MaxBytes) {
			return files, total, kerr.Wrap(kerr.ErrUnsafeArchive, "package exceeds extraction limits")
		}
		if err := writeFile(dest, rel, tr, hdr); err != nil {
			return files, total, err
		}
	}
}

// stripTop removes the first path segment and validates the rest.
func stripTop(name string) (string, bool, error) {
	if strings.ContainsRune(name, 0) || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") {
		return "", false, kerr.Wrap(kerr.ErrUnsafeArchive, "bad entry name %q", name)
	}
	parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
	if len(parts) < 2 {
		return "", false, nil // the top directory itself
	}
	rest := parts[1:]
	for _, p := range rest {
		if p == "" || p == "." || p == ".." {
			return "", false, kerr.Wrap(kerr.ErrUnsafeArchive, "bad entry name %q", name)
		}
	}
	rel := path.Join(rest...)
	if len(rel) >= 2 && rel[1] == ':' {
		return "", false, kerr.Wrap(kerr.ErrUnsafeArchive, "bad entry name %q", name)
	}
	return rel, true, nil
}

func writeFile(dest, rel string, src io.Reader, hdr *tar.Header) error {
	target := filepath.Join(dest, filepath.FromSlash(rel))
	if r, err := filepath.Rel(dest, target); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return kerr.Wrap(kerr.ErrUnsafeArchive, "entry %q escapes the package", hdr.Name)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if hdr.Mode&0o111 != 0 {
		mode = 0o755
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		if os.IsExist(err) {
			return kerr.Wrap(kerr.ErrUnsafeArchive, "duplicate entry %q", hdr.Name)
		}
		return err
	}
	n, err := io.Copy(f, io.LimitReader(src, hdr.Size+1))
	cerr := f.Close()
	if err != nil {
		return err
	}
	if n != hdr.Size {
		return kerr.Wrap(kerr.ErrUnsafeArchive, "entry %q size mismatch", hdr.Name)
	}
	if cerr != nil {
		return cerr
	}
	return os.Chmod(target, mode)
}

// Verifier checks downloaded bytes against an SRI integrity string
// ("sha512-<base64>", also sha256 and sha1).
type Verifier struct {
	h    hash.Hash
	want []byte
	sri  string
}

// NewVerifier parses sri. An empty sri yields a no-op verifier.
func NewVerifier(sri string) (*Verifier, error) {
	if sri == "" {
		return &Verifier{}, nil
	}
	first := strings.Fields(sri)[0]
	algo, b64, ok := strings.Cut(first, "-")
	if !ok {
		return nil, kerr.Wrap(kerr.ErrIntegrityMismatch, "malformed integrity %q", sri)
	}
	var h hash.Hash
	switch algo {
	case "sha512":
		h = sha512.New()
	case "sha256":
		h = sha256.New()
	case "sha1":
		h = sha1.New()
	default:
		return nil, kerr.Wrap(kerr.ErrIntegrityMismatch, "unsupported integrity algorithm %q", algo)
	}
	want, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, kerr.Wrap(kerr.ErrIntegrityMismatch, "malformed integrity %q", sri)
	}
	return &Verifier{h: h, want: want, sri: sri}, nil
}

// Tee returns a reader that feeds r through the verifier.
func (v *Verifier) Tee(r io.Reader) io.Reader {
	if v.h == nil {
		return r
	}
	return io.TeeReader(r, v.h)
}

// Check must be called after the whole stream was read.
func (v *Verifier) Check() error {
	if v.h == nil {
		return nil
	}
	if subtle.ConstantTimeCompare(v.h.Sum(nil), v.want) != 1 {
		return kerr.Wrap(kerr.ErrIntegrityMismatch, "downloaded content does not match %s", v.sri)
	}
	return nil
}
