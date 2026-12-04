package store

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/testutil/fakenpm"
)

func tgz(entries ...tar.Header) []byte {
	return fakenpm.BuildTgz(func(w *tar.Writer) {
		for _, h := range entries {
			body := ""
			if h.Typeflag == tar.TypeReg || h.Typeflag == 0 {
				body = "data"
				h.Typeflag = tar.TypeReg
				h.Size = int64(len(body))
			}
			_ = w.WriteHeader(&h)
			if body != "" {
				_, _ = w.Write([]byte(body))
			}
		}
	})
}

func TestExtractRejectsHostileArchives(t *testing.T) {
	cases := map[string][]byte{
		"traversal":   tgz(tar.Header{Name: "package/../evil.txt", Mode: 0o644}),
		"absolute":    tgz(tar.Header{Name: "/etc/evil", Mode: 0o644}),
		"backslash":   tgz(tar.Header{Name: `package\..\evil`, Mode: 0o644}),
		"symlink":     tgz(tar.Header{Name: "package/link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}),
		"hardlink":    tgz(tar.Header{Name: "package/hl", Typeflag: tar.TypeLink, Linkname: "package/x"}),
		"device":      tgz(tar.Header{Name: "package/dev", Typeflag: tar.TypeChar}),
		"duplicate":   tgz(tar.Header{Name: "package/a", Mode: 0o644}, tar.Header{Name: "package/a", Mode: 0o644}),
		"dotdot-deep": tgz(tar.Header{Name: "package/a/../../evil", Mode: 0o644}),
	}
	for name, data := range cases {
		dest := t.TempDir()
		_, _, err := ExtractTarball(bytes.NewReader(data), dest, ExtractLimits{})
		if !errors.Is(err, kerr.ErrUnsafeArchive) {
			t.Errorf("%s: want ErrUnsafeArchive, got %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(dest), "evil.txt")); err == nil {
			t.Errorf("%s: wrote outside dest", name)
		}
	}
	if _, _, err := ExtractTarball(strings.NewReader("not gzip"), t.TempDir(), ExtractLimits{}); !errors.Is(err, kerr.ErrUnsafeArchive) {
		t.Errorf("non-gzip: %v", err)
	}
}

func TestExtractLimitsAndModes(t *testing.T) {
	data := tgz(tar.Header{Name: "package/a", Mode: 0o644}, tar.Header{Name: "package/b", Mode: 0o644})
	if _, _, err := ExtractTarball(bytes.NewReader(data), t.TempDir(), ExtractLimits{MaxFiles: 1}); !errors.Is(err, kerr.ErrUnsafeArchive) {
		t.Fatalf("file limit: %v", err)
	}
	dest := t.TempDir()
	data = tgz(tar.Header{Name: "package/run.sh", Mode: 0o777}, tar.Header{Name: "package/lib/x.js", Mode: 0o666})
	n, _, err := ExtractTarball(bytes.NewReader(data), dest, ExtractLimits{})
	if err != nil || n != 2 {
		t.Fatalf("extract: %d %v", n, err)
	}
	if fi, _ := os.Stat(filepath.Join(dest, "run.sh")); fi.Mode().Perm() != 0o755 {
		t.Errorf("exec mode = %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(filepath.Join(dest, "lib", "x.js")); fi.Mode().Perm() != 0o644 {
		t.Errorf("plain mode = %v", fi.Mode().Perm())
	}
}

func TestVerifier(t *testing.T) {
	body := []byte("hello")
	sum := sha512.Sum512(body)
	good := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	v, err := NewVerifier(good)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, v.Tee(bytes.NewReader(body)))
	if err := v.Check(); err != nil {
		t.Fatalf("good: %v", err)
	}
	v, _ = NewVerifier(good)
	_, _ = io.Copy(io.Discard, v.Tee(bytes.NewReader([]byte("tampered"))))
	if err := v.Check(); !errors.Is(err, kerr.ErrIntegrityMismatch) {
		t.Fatalf("tampered: %v", err)
	}
	for _, bad := range []string{"nodash", "md5-AAAA", "sha512-!!!"} {
		if _, err := NewVerifier(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestKeyValidation(t *testing.T) {
	for _, k := range []Key{
		{"npm", "../evil", "1.0.0"}, {"npm", "a/b", "1.0.0"}, {"npm", "", "1.0.0"},
		{"npm", "ok", "1.0"}, {"../x", "ok", "1.0.0"}, {"npm", "..", "1.0.0"},
	} {
		if k.Validate() == nil {
			t.Errorf("%+v accepted", k)
		}
	}
	for _, k := range []Key{{"npm", "react", "18.3.1"}, {"npm", "@scope/pkg", "1.0.0-beta.1"}} {
		if err := k.Validate(); err != nil {
			t.Errorf("%+v rejected: %v", k, err)
		}
	}
}

func TestStorePutGetImmutable(t *testing.T) {
	ctx := context.Background()
	s, err := NewFilesystemPackageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(content string) PackageArtifact {
		dir, _ := s.Staging()
		_ = os.WriteFile(filepath.Join(dir, "index.js"), []byte(content), 0o644)
		id, files, size, _ := TreeID(dir)
		return PackageArtifact{Key: Key{"npm", "@s/pkg", "1.0.0"}, Dir: dir, Meta: Meta{Name: "@s/pkg", Version: "1.0.0", StoreID: id, Files: files, Size: size}}
	}
	a := put("one")
	if err := s.Put(ctx, a); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, a.Key)
	if err != nil || got.Meta.StoreID != a.Meta.StoreID {
		t.Fatalf("get: %v %+v", err, got)
	}
	if fi, _ := os.Stat(filepath.Join(got.Dir, "index.js")); fi.Mode().Perm()&0o222 != 0 {
		t.Errorf("stored file is writable: %v", fi.Mode())
	}
	// A second Put with different content must not replace the first.
	b := put("two")
	if err := s.Put(ctx, b); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(got.Dir, "index.js"))
	if string(data) != "one" {
		t.Fatalf("store content replaced: %q", data)
	}
	if _, err := os.Stat(b.Dir); err == nil {
		t.Error("staging dir was not discarded")
	}
	list, _ := s.List(ctx, "npm")
	if len(list) != 1 || list[0].Key.Name != "@s/pkg" {
		t.Fatalf("list: %+v", list)
	}
	if _, err := s.Get(ctx, Key{"npm", "missing", "1.0.0"}); !errors.Is(err, kerr.ErrNotInStore) {
		t.Fatalf("missing: %v", err)
	}
	if err := s.Remove(ctx, a.Key); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Has(ctx, a.Key); ok {
		t.Fatal("still present after remove")
	}
}

func TestTreeIDStable(t *testing.T) {
	mk := func(order []string) string {
		d := t.TempDir()
		for _, n := range order {
			_ = os.WriteFile(filepath.Join(d, n), []byte(n), 0o644)
		}
		id, _, _, _ := TreeID(d)
		return id
	}
	if mk([]string{"a", "b"}) != mk([]string{"b", "a"}) {
		t.Fatal("TreeID depends on creation order")
	}
	if mk([]string{"a"}) == mk([]string{"a", "b"}) {
		t.Fatal("TreeID ignores content")
	}
}
