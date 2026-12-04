package nodert

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/drexx-technologies/kwik/internal/kerr"
)

func nodeTgz(version string, extra func(w *tar.Writer)) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	top := "node-v" + version + "-linux-x64/"
	add := func(name, body string, mode int64) {
		_ = tw.WriteHeader(&tar.Header{Name: top + name, Mode: mode, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.WriteHeader(&tar.Header{Name: top, Typeflag: tar.TypeDir, Mode: 0o755})
	add("bin/node", "#!/bin/sh\necho v"+version+"\n", 0o755)
	add("lib/node_modules/npm/bin/npm-cli.js", "//npm", 0o644)
	_ = tw.WriteHeader(&tar.Header{Name: top + "bin/npm", Typeflag: tar.TypeSymlink, Linkname: "../lib/node_modules/npm/bin/npm-cli.js"})
	if extra != nil {
		extra(tw)
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

type dist struct {
	*httptest.Server
	hits atomic.Int64
}

func newDist(t *testing.T, tarballs map[string][]byte, tamperSums bool) *dist {
	t.Helper()
	d := &dist{}
	idx := `[{"version":"v23.1.0","lts":false,"files":["linux-x64"]},
	{"version":"v22.11.0","lts":"Jod","files":["linux-x64","win-x64-zip"]},
	{"version":"v22.2.0","lts":false,"files":["linux-x64"]},
	{"version":"v20.18.0","lts":"Iron","files":["linux-x64"]},
	{"version":"v24.0.0","lts":false,"files":["win-x64-zip"]}]`
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			_, _ = w.Write([]byte(idx))
			return
		}
		for v, data := range tarballs {
			file := "node-v" + v + "-linux-x64.tar.gz"
			if r.URL.Path == "/v"+v+"/SHASUMS256.txt" {
				sum := sha256.Sum256(data)
				h := hex.EncodeToString(sum[:])
				if tamperSums {
					h = strings.Repeat("0", 64)
				}
				fmt.Fprintf(w, "%s  %s\n", h, file)
				return
			}
			if r.URL.Path == "/v"+v+"/"+file {
				d.hits.Add(1)
				_, _ = w.Write(data)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(d.Close)
	return d
}

func mgr(d *dist, root string) *Manager {
	m := New(root, d.URL)
	m.GOOS, m.GOARCH = "linux", "amd64"
	return m
}

func TestResolveSpecs(t *testing.T) {
	d := newDist(t, nil, false)
	m := mgr(d, t.TempDir())
	ctx := context.Background()
	for spec, want := range map[string]string{"lts": "22.11.0", "latest": "23.1.0", "": "23.1.0", "22": "22.11.0", "v20": "20.18.0", "22.2.0": "22.2.0", ">=20 <22": "20.18.0"} {
		got, err := m.Resolve(ctx, spec)
		if err != nil || got != want {
			t.Errorf("%q = %q %v, want %s", spec, got, err, want)
		}
	}
	if _, err := m.Resolve(ctx, "18"); !errors.Is(err, kerr.ErrVersionNotFound) {
		t.Errorf("missing: %v", err)
	}
	if _, err := m.Resolve(ctx, "banana"); !errors.Is(err, kerr.ErrInvalidInput) {
		t.Errorf("garbage: %v", err)
	}
	// 24.0.0 has no linux build, so it must never be chosen here.
	if v, _ := m.Resolve(ctx, "24"); v != "" {
		t.Errorf("picked a version without a platform build: %s", v)
	}
}

func TestInstallFindRemove(t *testing.T) {
	d := newDist(t, map[string][]byte{"22.11.0": nodeTgz("22.11.0", nil)}, false)
	m := mgr(d, t.TempDir())
	ctx := context.Background()
	v, downloaded, err := m.Install(ctx, "22")
	if err != nil || v != "22.11.0" || !downloaded {
		t.Fatalf("%v %v %v", v, downloaded, err)
	}
	if fi, err := os.Stat(filepath.Join(m.BinDir(v), "node")); err != nil || fi.Mode().Perm()&0o111 == 0 {
		t.Fatalf("node binary missing or not executable: %v", err)
	}
	if target, err := os.Readlink(filepath.Join(m.BinDir(v), "npm")); err != nil || target != "../lib/node_modules/npm/bin/npm-cli.js" {
		t.Fatalf("npm symlink: %q %v", target, err)
	}
	if _, downloaded, err := m.Install(ctx, "22.11.0"); err != nil || downloaded || d.hits.Load() != 1 {
		t.Fatalf("second install should be a no-op: %v %v hits=%d", err, downloaded, d.hits.Load())
	}
	if got, ok := m.Find("22"); !ok || got != "22.11.0" {
		t.Fatalf("find: %q %v", got, ok)
	}
	if _, ok := m.Find("20"); ok {
		t.Fatal("found a runtime that is not installed")
	}
	if ents, _ := os.ReadDir(filepath.Join(m.Root, ".tmp")); len(ents) != 0 {
		t.Fatalf("temp files left behind: %v", ents)
	}
	if err := m.Remove("22.11.0"); err != nil {
		t.Fatal(err)
	}
	if list, _ := m.Installed(); len(list) != 0 {
		t.Fatalf("still installed: %v", list)
	}
	if err := m.Remove("22.11.0"); !errors.Is(err, kerr.ErrRuntimeNotInstalled) {
		t.Fatalf("remove missing: %v", err)
	}
	if err := m.Remove("../x"); !errors.Is(err, kerr.ErrInvalidInput) {
		t.Fatalf("remove traversal: %v", err)
	}
}

func TestChecksumMismatchInstallsNothing(t *testing.T) {
	d := newDist(t, map[string][]byte{"22.11.0": nodeTgz("22.11.0", nil)}, true)
	m := mgr(d, t.TempDir())
	if _, _, err := m.Install(context.Background(), "22"); !errors.Is(err, kerr.ErrIntegrityMismatch) {
		t.Fatalf("want integrity mismatch, got %v", err)
	}
	if list, _ := m.Installed(); len(list) != 0 {
		t.Fatal("tampered runtime was installed")
	}
}

func TestHostileRuntimeArchives(t *testing.T) {
	cases := map[string]func(w *tar.Writer){
		"symlink escape": func(w *tar.Writer) {
			_ = w.WriteHeader(&tar.Header{Name: "node-v22.11.0-linux-x64/lib/evil", Typeflag: tar.TypeSymlink, Linkname: "../../../../etc"})
		},
		"absolute symlink": func(w *tar.Writer) {
			_ = w.WriteHeader(&tar.Header{Name: "node-v22.11.0-linux-x64/lib/evil", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
		},
		"traversal": func(w *tar.Writer) {
			_ = w.WriteHeader(&tar.Header{Name: "node-v22.11.0-linux-x64/../../escape", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
			_, _ = w.Write([]byte("x"))
		},
		"write through symlink": func(w *tar.Writer) {
			_ = w.WriteHeader(&tar.Header{Name: "node-v22.11.0-linux-x64/lib/link", Typeflag: tar.TypeSymlink, Linkname: "."})
			_ = w.WriteHeader(&tar.Header{Name: "node-v22.11.0-linux-x64/lib/link/x", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
			_, _ = w.Write([]byte("x"))
		},
		"hardlink": func(w *tar.Writer) {
			_ = w.WriteHeader(&tar.Header{Name: "node-v22.11.0-linux-x64/h", Typeflag: tar.TypeLink, Linkname: "bin/node"})
		},
	}
	for name, extra := range cases {
		d := newDist(t, map[string][]byte{"22.11.0": nodeTgz("22.11.0", extra)}, false)
		m := mgr(d, t.TempDir())
		_, _, err := m.Install(context.Background(), "22")
		if !errors.Is(err, kerr.ErrUnsafeArchive) {
			t.Errorf("%s: want unsafe archive, got %v", name, err)
		}
		if list, _ := m.Installed(); len(list) != 0 {
			t.Errorf("%s: hostile runtime installed", name)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(m.Root), "escape")); err == nil {
			t.Errorf("%s: escaped the staging directory", name)
		}
	}
}

func TestExtractZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{"node-v22.11.0-win-x64/node.exe": "MZ", "node-v22.11.0-win-x64/npm.cmd": "@echo"} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	dest := t.TempDir()
	if err := extractZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()), dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "node.exe")); string(b) != "MZ" {
		t.Fatal("node.exe not extracted at the runtime root")
	}
	buf.Reset()
	zw = zip.NewWriter(&buf)
	w, _ := zw.Create("top/../../evil.txt")
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	if err := extractZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()), t.TempDir()); !errors.Is(err, kerr.ErrUnsafeArchive) {
		t.Fatalf("zip traversal: %v", err)
	}
}
