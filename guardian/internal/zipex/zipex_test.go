package zipex

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
)

func writeZip(t *testing.T, build func(zw *zip.Writer)) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	build(zw)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "a.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func add(t *testing.T, zw *zip.Writer, h zip.FileHeader, body string) {
	t.Helper()
	w, err := zw.CreateHeader(&h)
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(body))
}

func TestCreateExtractRoundTripAndDeterminism(t *testing.T) {
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "src"), 0o755)
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(src, "src", "run.sh"), []byte("#!/bin/sh\n"), 0o755)
	ha, _, _ := hashing.File(filepath.Join(src, "a.txt"))
	entries := []Entry{
		{Name: "a.txt", AbsPath: filepath.Join(src, "a.txt"), Mode: 0o644, Hash: ha},
		{Name: "src/run.sh", AbsPath: filepath.Join(src, "src", "run.sh"), Mode: 0o755},
	}
	var b1, b2 bytes.Buffer
	if err := Create(&b1, entries); err != nil {
		t.Fatal(err)
	}
	if err := Create(&b2, entries); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1.Bytes(), b2.Bytes()) {
		t.Fatal("archives are not deterministic")
	}
	zp := filepath.Join(t.TempDir(), "x.zip")
	os.WriteFile(zp, b1.Bytes(), 0o600)
	dest := t.TempDir()
	got, err := Extract(zp, dest, Limits{})
	if err != nil || len(got) != 2 {
		t.Fatalf("extract: %v %v", got, err)
	}
	fi, err := os.Stat(filepath.Join(dest, "src", "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no executable bit: its files always report 0666, so there is
	// nothing to preserve there. Everywhere else the mode must survive.
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode not preserved: %v", fi)
	}
}

func TestCreateDetectsFileChangedAfterHashing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("one"), 0o644)
	err := Create(&bytes.Buffer{}, []Entry{{Name: "f", AbsPath: p, Mode: 0o644, Hash: hashing.Bytes([]byte("two"))}})
	if !errors.Is(err, gerr.ErrIntegrityMismatch) {
		t.Fatalf("want integrity mismatch, got %v", err)
	}
}

func TestExtractRejectsMaliciousArchives(t *testing.T) {
	regular := zip.FileHeader{Name: "ok.txt", Method: zip.Deflate}
	_ = regular
	cases := map[string]func(zw *zip.Writer){
		"parent traversal": func(zw *zip.Writer) { add(t, zw, zip.FileHeader{Name: "../evil.txt"}, "x") },
		"nested traversal": func(zw *zip.Writer) { add(t, zw, zip.FileHeader{Name: "a/../../evil.txt"}, "x") },
		"absolute path":    func(zw *zip.Writer) { add(t, zw, zip.FileHeader{Name: "/etc/evil.txt"}, "x") },
		"backslash":        func(zw *zip.Writer) { add(t, zw, zip.FileHeader{Name: `..\evil.txt`}, "x") },
		"drive letter":     func(zw *zip.Writer) { add(t, zw, zip.FileHeader{Name: `C:evil.txt`}, "x") },
		"symlink": func(zw *zip.Writer) {
			h := zip.FileHeader{Name: "link"}
			h.SetMode(fs.ModeSymlink | 0o777)
			add(t, zw, h, "/etc/passwd")
		},
		"device file": func(zw *zip.Writer) {
			h := zip.FileHeader{Name: "dev"}
			h.SetMode(fs.ModeDevice | 0o666)
			add(t, zw, h, "")
		},
		"named pipe": func(zw *zip.Writer) {
			h := zip.FileHeader{Name: "pipe"}
			h.SetMode(fs.ModeNamedPipe | 0o666)
			add(t, zw, h, "")
		},
		"duplicate names": func(zw *zip.Writer) {
			add(t, zw, zip.FileHeader{Name: "d.txt"}, "1")
			add(t, zw, zip.FileHeader{Name: "d.txt"}, "2")
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "dest")
			_, err := Extract(writeZip(t, build), dest, Limits{})
			if !errors.Is(err, gerr.ErrUnsafeArchive) {
				t.Fatalf("want ErrUnsafeArchive, got %v", err)
			}
			// Nothing may be written outside, and validation happens before any write.
			entries, _ := os.ReadDir(dest)
			if len(entries) != 0 {
				t.Fatalf("files were written despite rejection: %v", entries)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(dest), "evil.txt")); err == nil {
				t.Fatal("traversal wrote outside destination")
			}
		})
	}
}

func TestExtractStripsDangerousPermissions(t *testing.T) {
	p := writeZip(t, func(zw *zip.Writer) {
		h := zip.FileHeader{Name: "suid"}
		h.SetMode(fs.ModeSetuid | fs.ModeSetgid | 0o777)
		add(t, zw, h, "x")
		h2 := zip.FileHeader{Name: "noperm"}
		h2.SetMode(0o000)
		add(t, zw, h2, "x")
	})
	dest := t.TempDir()
	if _, err := Extract(p, dest, Limits{}); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(filepath.Join(dest, "suid"))
	if fi.Mode()&(fs.ModeSetuid|fs.ModeSetgid) != 0 {
		t.Fatal("setuid/setgid survived extraction")
	}
	fi, _ = os.Stat(filepath.Join(dest, "noperm"))
	if fi.Mode().Perm()&0o600 != 0o600 {
		t.Fatalf("owner rw not forced: %v", fi.Mode())
	}
}

func TestExtractRefusesToWriteThroughSymlinkedDir(t *testing.T) {
	outside := t.TempDir()
	dest := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dest, "sub")); err != nil {
		t.Skip("symlinks unavailable")
	}
	p := writeZip(t, func(zw *zip.Writer) { add(t, zw, zip.FileHeader{Name: "sub/pwn.txt"}, "x") })
	if _, err := Extract(p, dest, Limits{}); !errors.Is(err, gerr.ErrUnsafeArchive) {
		t.Fatalf("want ErrUnsafeArchive, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "pwn.txt")); err == nil {
		t.Fatal("wrote through symlink")
	}
}

func TestExtractLimits(t *testing.T) {
	p := writeZip(t, func(zw *zip.Writer) {
		add(t, zw, zip.FileHeader{Name: "a"}, "12345")
		add(t, zw, zip.FileHeader{Name: "b"}, "12345")
	})
	if _, err := Extract(p, t.TempDir(), Limits{MaxFiles: 1}); !errors.Is(err, gerr.ErrUnsafeArchive) {
		t.Fatalf("file limit: %v", err)
	}
	if _, err := Extract(p, t.TempDir(), Limits{MaxTotalBytes: 6}); !errors.Is(err, gerr.ErrUnsafeArchive) {
		t.Fatalf("size limit: %v", err)
	}
}
