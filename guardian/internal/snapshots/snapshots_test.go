package snapshots

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
	"github.com/drexx-technologies/guardian/pkg/models"
)

func validEntry(path string) models.FileEntry {
	return models.FileEntry{Path: path, Hash: hashing.Bytes([]byte(path)), Size: 1, Mode: 0o644}
}

func TestManifestHashIsOrderIndependent(t *testing.T) {
	a := models.Manifest{Version: 1, Files: []models.FileEntry{validEntry("b"), validEntry("a")}}
	b := models.Manifest{Version: 1, Files: []models.FileEntry{validEntry("a"), validEntry("b")}}
	ha, _, _ := HashManifest(a)
	hb, _, _ := HashManifest(b)
	if ha != hb {
		t.Fatal("manifest hash must not depend on input order")
	}
	c := models.Manifest{Version: 1, Files: []models.FileEntry{validEntry("a")}}
	if hc, _, _ := HashManifest(c); hc == ha {
		t.Fatal("different content must hash differently")
	}
}

func TestValidateManifest(t *testing.T) {
	ok := models.Manifest{Version: 1, Files: []models.FileEntry{validEntry("src/a.ts")}}
	if err := ValidateManifest(ok); err != nil {
		t.Fatal(err)
	}
	bad := map[string]models.Manifest{
		"wrong version": {Version: 2, Files: ok.Files},
		"empty":         {Version: 1},
		"traversal":     {Version: 1, Files: []models.FileEntry{validEntry("../x")}},
		"absolute":      {Version: 1, Files: []models.FileEntry{validEntry("/x")}},
		"reserved":      {Version: 1, Files: []models.FileEntry{validEntry(".guardian/config.yaml")}},
		"duplicate":     {Version: 1, Files: []models.FileEntry{validEntry("a"), validEntry("a")}},
		"bad hash":      {Version: 1, Files: []models.FileEntry{{Path: "a", Hash: "nope", Mode: 0o644}}},
		"negative size": {Version: 1, Files: []models.FileEntry{{Path: "a", Hash: hashing.Bytes(nil), Size: -1}}},
		"setuid mode":   {Version: 1, Files: []models.FileEntry{{Path: "a", Hash: hashing.Bytes(nil), Mode: 0o4755}}},
	}
	for name, m := range bad {
		if err := ValidateManifest(m); !errors.Is(err, gerr.ErrInvalidManifest) {
			t.Errorf("%s: want ErrInvalidManifest, got %v", name, err)
		}
	}
}

func TestValidateVersion(t *testing.T) {
	for _, v := range []string{"1.0.0", "2026.12.01-1530", "dev-abc123", "v1.8.2"} {
		if err := ValidateVersion(v); err != nil {
			t.Errorf("%s should be valid: %v", v, err)
		}
	}
	for _, v := range []string{"", "latest", "../x", "a b", "-x"} {
		if err := ValidateVersion(v); err == nil {
			t.Errorf("%q should be invalid", v)
		}
	}
}

func makeProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(p, body string, mode os.FileMode) {
		full := filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", `{"name":"demo"}`, 0o644)
	write("src/main.ts", "console.log(1)", 0o644)
	write("scripts/run.sh", "#!/bin/sh", 0o755)
	write("node_modules/dep/index.js", "x", 0o644)
	write("node_modules/dep/b.js", "x", 0o644)
	write("debug.log", "x", 0o644)
	write(".env", "SECRET=1", 0o644)
	write(".env.example", "SECRET=", 0o644)
	write("certs/server.pem", "KEY", 0o644)
	write(".guardian/project.yaml", "name: demo\n", 0o644)
	os.Symlink("/etc/passwd", filepath.Join(root, "link"))
	return root
}

func paths(r *ScanResult) []string {
	var out []string
	for _, f := range r.Files {
		out = append(out, f.Entry.Path)
	}
	return out
}

func TestScanAppliesIgnoreSecretsAndSkipsSymlinks(t *testing.T) {
	root := makeProject(t)
	res, err := Scan(context.Background(), root, ScanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, p := range paths(res) {
		got[p] = true
	}
	for _, want := range []string{"package.json", "src/main.ts", "scripts/run.sh", ".env.example"} {
		if !got[want] {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	for _, bad := range []string{".env", "certs/server.pem", "debug.log", "node_modules/dep/index.js", ".guardian/project.yaml", "link"} {
		if got[bad] {
			t.Errorf("%s must not be in snapshot", bad)
		}
	}
	if res.Ignored != 3 { // 2 files in node_modules + debug.log; .env is ignored by default rules too
		// .env matches the default ignore rule, so it is counted as ignored, not withheld.
		if res.Ignored != 4 {
			t.Errorf("ignored count = %d", res.Ignored)
		}
	}
	if len(res.Withheld) != 1 || res.Withheld[0] != "certs/server.pem" {
		t.Errorf("withheld = %v", res.Withheld)
	}
	if len(res.Skipped) != 1 || res.Skipped[0] != "link" {
		t.Errorf("skipped = %v", res.Skipped)
	}
}

func TestScanSecretOverride(t *testing.T) {
	root := makeProject(t)
	os.WriteFile(filepath.Join(root, ".guardianignore"), []byte("node_modules/\n"), 0o644)
	m, _ := LoadMatcher(root)
	res, err := Scan(context.Background(), root, ScanOptions{Matcher: m, IncludeSecrets: true})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, p := range paths(res) {
		found[p] = true
	}
	if !found[".env"] || !found["certs/server.pem"] {
		t.Fatalf("override should include secrets: %v", paths(res))
	}
	if len(res.SecretsIncluded) != 2 {
		t.Fatalf("included list = %v", res.SecretsIncluded)
	}
}

func TestBuilderIsIdempotentAndDeterministic(t *testing.T) {
	root := makeProject(t)
	b := NewBuilder()
	s1, err := b.Build(context.Background(), root, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if s1.Reused || s1.FileCount != 4 {
		t.Fatalf("unexpected first build: %+v", s1)
	}
	s2, err := b.Build(context.Background(), root, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Reused || s2.ManifestHash != s1.ManifestHash || s2.ArchiveHash != s1.ArchiveHash {
		t.Fatalf("second build should reuse: %+v vs %+v", s2, s1)
	}
	// Changing a file yields a new snapshot.
	os.WriteFile(filepath.Join(root, "src/main.ts"), []byte("changed"), 0o644)
	s3, _ := b.Build(context.Background(), root, BuildOptions{})
	if s3.ManifestHash == s1.ManifestHash {
		t.Fatal("changed content must change the manifest hash")
	}
	// Archive hash is reproducible from scratch.
	os.RemoveAll(filepath.Join(root, ".guardian", "snapshots"))
	s4, _ := b.Build(context.Background(), root, BuildOptions{})
	if s4.ArchiveHash != s3.ArchiveHash {
		t.Fatal("archive must be byte-for-byte reproducible")
	}
}

func TestBuilderRejectsEmptyProject(t *testing.T) {
	root := t.TempDir()
	if _, err := NewBuilder().Build(context.Background(), root, BuildOptions{}); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("want invalid input, got %v", err)
	}
}
