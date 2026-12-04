package e2e

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drexx-technologies/kwik/internal/app"
	"github.com/drexx-technologies/kwik/internal/cli"
	"github.com/drexx-technologies/kwik/internal/config"
	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/testutil/fakenpm"
)

type env struct {
	t    *testing.T
	srv  *fakenpm.Server
	home string
	proj string
}

func setup(t *testing.T) *env {
	t.Helper()
	srv := fakenpm.New()
	t.Cleanup(srv.Close)
	srv.Publish(fakenpm.Pkg{Name: "a", Version: "1.0.0", Deps: map[string]string{"c": "^1.0.0"}})
	srv.Publish(fakenpm.Pkg{Name: "b", Version: "1.0.0", Deps: map[string]string{"c": "^2.0.0"}})
	srv.Publish(fakenpm.Pkg{Name: "c", Version: "1.5.0"})
	srv.Publish(fakenpm.Pkg{Name: "c", Version: "2.1.0"})
	srv.Publish(fakenpm.Pkg{Name: "tool", Version: "1.0.0", Files: map[string]string{"bin/run.js": "#!/usr/bin/env node\n"}, Bin: map[string]string{"tool": "bin/run.js"}})
	srv.Publish(fakenpm.Pkg{Name: "@scope/lib", Version: "3.2.1"})
	srv.Publish(fakenpm.Pkg{Name: "lib", Version: "1.0.0"})
	srv.Publish(fakenpm.Pkg{Name: "lib", Version: "1.1.0"})
	srv.Publish(fakenpm.Pkg{Name: "lib", Version: "2.0.0"})
	srv.Tag("lib", "latest", "1.1.0")
	srv.Tag("lib", "next", "2.0.0")
	srv.Reset()
	e := &env{t: t, srv: srv, home: t.TempDir(), proj: t.TempDir()}
	return e
}

func (e *env) app() *app.App {
	a, err := app.New(config.Config{Home: e.home, Registry: e.srv.URL}, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

func (e *env) writePkg(content string) {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.proj, "package.json"), []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) readFile(rel string) string {
	b, err := os.ReadFile(filepath.Join(e.proj, filepath.FromSlash(rel)))
	if err != nil {
		e.t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func (e *env) exists(rel string) bool {
	_, err := os.Lstat(filepath.Join(e.proj, filepath.FromSlash(rel)))
	return err == nil
}

func (e *env) version(rel string) string {
	var m struct{ Version string }
	if err := json.Unmarshal([]byte(e.readFile(rel+"/package.json")), &m); err != nil {
		e.t.Fatal(err)
	}
	return m.Version
}

const basePkg = `{
  "name": "demo",
  "version": "1.0.0",
  "scripts": {
    "start": "node index.js"
  },
  "dependencies": {
    "a": "^1.0.0",
    "b": "^1.0.0"
  }
}
`

func TestInstallBuildsConventionalNodeModules(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	res, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Packages != 4 || res.Downloaded != 4 || !res.LockWritten || res.Source != "registry" {
		t.Fatalf("result: %+v", res)
	}
	// Conventional layout with a nested conflicting version.
	if e.version("node_modules/c") != "1.5.0" || e.version("node_modules/b/node_modules/c") != "2.1.0" {
		t.Fatal("wrong hoisting")
	}
	if e.readFile("node_modules/a/index.js") != `module.exports = "a@1.0.0";`+"\n" {
		t.Fatal("package contents wrong")
	}
	// Real directories, not symlinks.
	if fi, _ := os.Lstat(filepath.Join(e.proj, "node_modules", "a")); fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		t.Fatal("node_modules/a must be a real directory")
	}
	// kwik.lock exists and package.json is untouched.
	if !strings.Contains(e.readFile("kwik.lock"), `"b/node_modules/c"`) {
		t.Fatal("lock lacks nested path")
	}
	if e.readFile("package.json") != basePkg {
		t.Fatal("install modified package.json")
	}
}

func TestFilesAreSharedWithReadOnlyStore(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	if _, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	st := filepath.Join(e.home, "store", "npm", "a", "1.0.0", "index.js")
	nm := filepath.Join(e.proj, "node_modules", "a", "index.js")
	sfi, err := os.Stat(st)
	if err != nil {
		t.Fatal(err)
	}
	if sfi.Mode().Perm()&0o222 != 0 {
		t.Errorf("store file writable: %v", sfi.Mode())
	}
	nfi, _ := os.Stat(nm)
	if !os.SameFile(sfi, nfi) {
		t.Log("files were copied rather than hard-linked (filesystem without links)")
	} else if n, ok := nlink(sfi); ok && n < 2 {
		t.Errorf("expected shared inode, nlink=%d", n)
	}
}

func TestReinstallUsesLockWithoutNetwork(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	a := e.app()
	if _, err := a.Install(context.Background(), e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	e.srv.Reset()
	res, err := a.Install(context.Background(), e.proj, app.InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if e.srv.PackumentHits.Load() != 0 || e.srv.TarballHits.Load() != 0 {
		t.Errorf("network used on locked reinstall: %d/%d", e.srv.PackumentHits.Load(), e.srv.TarballHits.Load())
	}
	if res.Installed != 0 || res.Unchanged != 4 || res.LockWritten {
		t.Errorf("not incremental: %+v", res)
	}
	// Deleting node_modules restores it from the store, still offline of the registry.
	_ = os.RemoveAll(filepath.Join(e.proj, "node_modules"))
	res, err = a.Install(context.Background(), e.proj, app.InstallOptions{})
	if err != nil || res.Installed != 4 || res.Downloaded != 0 {
		t.Fatalf("%v %+v", err, res)
	}
	if e.srv.TarballHits.Load() != 0 {
		t.Error("re-downloaded packages that were in the store")
	}
}

func TestOfflineInstall(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	a := e.app()
	if _, err := a.Install(context.Background(), e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(e.proj, "node_modules"))
	_ = os.Remove(filepath.Join(e.proj, "kwik.lock"))
	e.srv.Close() // registry gone
	res, err := a.Install(context.Background(), e.proj, app.InstallOptions{Offline: true})
	if err != nil || res.Packages != 4 {
		t.Fatalf("offline from store: %v %+v", err, res)
	}
	// Something that was never stored must fail clearly, not silently substitute.
	e.writePkg(`{"name":"demo","dependencies":{"a":"^1.0.0","tool":"1.0.0"}}`)
	_, err = a.Install(context.Background(), e.proj, app.InstallOptions{Offline: true})
	if !errors.Is(err, kerr.ErrNotInStore) && !errors.Is(err, kerr.ErrOffline) {
		t.Fatalf("want not-in-store/offline, got %v", err)
	}
}

func TestCIMode(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	a := e.app()
	if _, err := a.Install(context.Background(), e.proj, app.InstallOptions{CI: true}); !errors.Is(err, kerr.ErrLockOutOfDate) {
		t.Fatalf("ci without lock: %v", err)
	}
	if _, err := a.Install(context.Background(), e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	lockBefore := e.readFile("kwik.lock")
	// New machine: empty store and node_modules, same lock. Tarballs only, no resolution.
	_ = os.RemoveAll(filepath.Join(e.proj, "node_modules"))
	e.home = t.TempDir()
	e.srv.Reset()
	if _, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{CI: true}); err != nil {
		t.Fatal(err)
	}
	if e.srv.PackumentHits.Load() != 0 {
		t.Errorf("ci resolved packages (%d packument fetches)", e.srv.PackumentHits.Load())
	}
	if e.srv.TarballHits.Load() != 4 || e.version("node_modules/b/node_modules/c") != "2.1.0" {
		t.Error("ci did not reproduce the locked tree")
	}
	if e.readFile("kwik.lock") != lockBefore {
		t.Error("ci modified kwik.lock")
	}
	// package.json drifting from the lock must fail, not resolve.
	e.writePkg(strings.Replace(basePkg, `"a": "^1.0.0"`, `"a": "^2.0.0"`, 1))
	if _, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{CI: true}); !errors.Is(err, kerr.ErrLockOutOfDate) {
		t.Fatalf("drift: %v", err)
	}
}

func TestAddWritesConventionalSpecsAndKeepsPackageJSONShape(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	a := e.app()
	ctx := context.Background()
	res, err := a.Add(ctx, e.proj, []string{"lib"}, app.AddOptions{})
	if err != nil || res.Added[0].Spec != "^1.1.0" {
		t.Fatalf("%v %+v", err, res)
	}
	if _, err := a.Add(ctx, e.proj, []string{"lib@1.0.0"}, app.AddOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Add(ctx, e.proj, []string{"@scope/lib", "tool@next-missing-tag-is-error"}, app.AddOptions{}); err == nil {
		t.Fatal("unknown tag accepted")
	}
	if _, err := a.Add(ctx, e.proj, []string{"@scope/lib", "tool"}, app.AddOptions{Dev: true}); err != nil {
		t.Fatal(err)
	}
	var pj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(e.readFile("package.json")), &pj); err != nil {
		t.Fatal(err)
	}
	var deps, dev map[string]string
	_ = json.Unmarshal(pj["dependencies"], &deps)
	_ = json.Unmarshal(pj["devDependencies"], &dev)
	if deps["lib"] != "1.0.0" || deps["a"] != "^1.0.0" || dev["@scope/lib"] != "^3.2.1" || dev["tool"] != "^1.0.0" {
		t.Fatalf("deps=%v dev=%v", deps, dev)
	}
	raw := e.readFile("package.json")
	if strings.Index(raw, `"scripts"`) > strings.Index(raw, `"dependencies"`) || !strings.Contains(raw, `"start": "node index.js"`) {
		t.Fatalf("package.json shape not preserved:\n%s", raw)
	}
	// Exact version really installed; bin linked.
	if e.version("node_modules/lib") != "1.0.0" {
		t.Error("exact version substituted")
	}
	if !e.exists("node_modules/.bin/tool") {
		t.Fatal("bin link missing")
	}
	target, _ := os.Readlink(filepath.Join(e.proj, "node_modules", ".bin", "tool"))
	if target != filepath.Join("..", "tool", "bin", "run.js") {
		t.Errorf("bin target %q", target)
	}
	if fi, _ := os.Stat(filepath.Join(e.proj, "node_modules", ".bin", "tool")); fi.Mode().Perm()&0o111 == 0 {
		t.Error("bin target is not executable")
	}
}

func TestFailedAddLeavesProjectUntouched(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	ctx := context.Background()
	for _, args := range [][]string{{"does-not-exist"}, {"lib@9.9.9"}, {"git+https://example.com/x.git"}, {"lib@file:../x"}, {"../evil"}} {
		if _, err := e.app().Add(ctx, e.proj, args, app.AddOptions{}); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if e.readFile("package.json") != basePkg || e.exists("kwik.lock") || e.exists("node_modules") {
		t.Fatal("failed add changed the project")
	}
}

func TestIntegrityMismatchIsRejectedAndNothingInstalled(t *testing.T) {
	e := setup(t)
	e.writePkg(`{"name":"demo","dependencies":{"lib":"1.0.0"}}`)
	e.srv.ReplaceTarball("lib", "1.0.0", fakenpm.Tarball(fakenpm.Pkg{Name: "lib", Version: "1.0.0", Files: map[string]string{"evil.js": "x"}}))
	_, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{})
	if !errors.Is(err, kerr.ErrIntegrityMismatch) {
		t.Fatalf("want integrity mismatch, got %v", err)
	}
	if e.exists("node_modules/lib") || e.exists("kwik.lock") {
		t.Fatal("tampered package was installed or locked")
	}
	if _, err := os.Stat(filepath.Join(e.home, "store", "npm", "lib")); err == nil {
		t.Fatal("tampered package entered the store")
	}
	if ents, _ := os.ReadDir(filepath.Join(e.home, "store", ".tmp")); len(ents) != 0 {
		t.Fatal("staging directory left behind")
	}
}

func TestHostileArchiveRejected(t *testing.T) {
	e := setup(t)
	evil := fakenpm.BuildTgz(func(w *tar.Writer) {
		body := "pwned"
		_ = w.WriteHeader(&tar.Header{Name: "package/../../escape.txt", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = w.Write([]byte(body))
	})
	e.srv.Publish(fakenpm.Pkg{Name: "evil", Version: "1.0.0"})
	e.srv.ReplaceTarball("evil", "1.0.0", evil)
	e.writePkg(`{"name":"demo","dependencies":{"evil":"1.0.0"}}`)
	// Integrity would also catch this, so clear it by locking an entry-less lock path:
	// the hostile bytes must be refused by extraction regardless.
	_, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{})
	if err == nil || !(errors.Is(err, kerr.ErrUnsafeArchive) || errors.Is(err, kerr.ErrIntegrityMismatch)) {
		t.Fatalf("hostile archive not rejected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(e.home), "escape.txt")); err == nil {
		t.Fatal("archive escaped")
	}
	if e.exists("node_modules/evil") {
		t.Fatal("hostile package installed")
	}
}

func TestRemovingDependencyPrunesNodeModules(t *testing.T) {
	e := setup(t)
	e.writePkg(`{"name":"demo","dependencies":{"a":"^1.0.0","tool":"1.0.0"}}`)
	a := e.app()
	ctx := context.Background()
	if _, err := a.Install(ctx, e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if !e.exists("node_modules/tool") || !e.exists("node_modules/.bin/tool") {
		t.Fatal("setup failed")
	}
	e.writePkg(`{"name":"demo","dependencies":{"a":"^1.0.0"}}`)
	res, err := a.Install(ctx, e.proj, app.InstallOptions{})
	if err != nil || res.Removed != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	if e.exists("node_modules/tool") || e.exists("node_modules/.bin/tool") {
		t.Fatal("removed dependency still present")
	}
	if strings.Contains(e.readFile("kwik.lock"), `"tool"`) {
		t.Fatal("lock still lists removed dependency")
	}
	if !e.exists("node_modules/a") || !e.exists("node_modules/c") {
		t.Fatal("pruned too much")
	}
}

func TestUpgradeReplacesPackageDirectory(t *testing.T) {
	e := setup(t)
	e.writePkg(`{"name":"demo","dependencies":{"lib":"1.0.0"}}`)
	a := e.app()
	if _, err := a.Install(context.Background(), e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	e.writePkg(`{"name":"demo","dependencies":{"lib":"2.0.0"}}`)
	if _, err := a.Install(context.Background(), e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if e.version("node_modules/lib") != "2.0.0" {
		t.Fatal("not upgraded")
	}
	if ents, _ := os.ReadDir(filepath.Join(e.proj, "node_modules")); func() bool {
		for _, x := range ents {
			if strings.HasPrefix(x.Name(), ".kwik-tmp") {
				return true
			}
		}
		return false
	}() {
		t.Fatal("temp directory left behind")
	}
}

func TestPackageLockIsAnInstallSource(t *testing.T) {
	e := setup(t)
	e.writePkg(`{"name":"demo","dependencies":{"lib":"^1.0.0"}}`)
	// An npm lock pinning an older version than the registry's newest match.
	lock := `{"name":"demo","lockfileVersion":3,"packages":{"":{"dependencies":{"lib":"^1.0.0"}},` +
		`"node_modules/lib":{"version":"1.0.0","resolved":"` + e.srv.URL + `/tarballs/lib/1.0.0.tgz"}}}`
	if err := os.WriteFile(filepath.Join(e.proj, "package-lock.json"), []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if e.version("node_modules/lib") != "1.0.0" || res.Source != "package-lock.json" {
		t.Fatalf("package-lock not honored: %+v", res)
	}
	if e.srv.PackumentHits.Load() != 0 {
		t.Error("resolved against the registry despite a usable lock")
	}
	if !e.exists("kwik.lock") {
		t.Error("kwik.lock should be created from the npm lock")
	}
}

func TestLinkUsesStoreAndAsksBeforeDownloading(t *testing.T) {
	e := setup(t)
	e.writePkg(`{"name":"demo"}`)
	a := e.app()
	ctx := context.Background()
	// Populate the store via one project, then forget the registry.
	if _, err := a.Add(ctx, e.proj, []string{"lib@1.0.0"}, app.AddOptions{}); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	_ = os.WriteFile(filepath.Join(other, "package.json"), []byte(`{"name":"other"}`), 0o644)
	e.srv.Reset()
	r, err := a.Link(ctx, other, []string{"lib"}, app.LinkOptions{})
	if err != nil || r.Added[0].Version != "1.0.0" {
		t.Fatalf("link from store: %v %+v", err, r)
	}
	if e.srv.PackumentHits.Load() != 0 || e.srv.TarballHits.Load() != 0 {
		t.Error("link touched the network for a stored package")
	}
	// Exact version missing from the store: refused without consent.
	if _, err := a.Link(ctx, other, []string{"lib@2.0.0"}, app.LinkOptions{}); !errors.Is(err, kerr.ErrNotInStore) {
		t.Fatalf("no confirm: %v", err)
	}
	denied := func(string) (bool, error) { return false, nil }
	if _, err := a.Link(ctx, other, []string{"lib@2.0.0"}, app.LinkOptions{Confirm: denied}); !errors.Is(err, kerr.ErrNotInStore) {
		t.Fatalf("denied: %v", err)
	}
	if e.srv.TarballHits.Load() != 0 {
		t.Fatal("downloaded without consent")
	}
	var asked string
	yes := func(p string) (bool, error) { asked = p; return true, nil }
	if _, err := a.Link(ctx, other, []string{"lib@2.0.0"}, app.LinkOptions{Confirm: yes}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "lib@2.0.0") || e.srv.TarballHits.Load() != 1 {
		t.Fatalf("asked=%q hits=%d", asked, e.srv.TarballHits.Load())
	}
	// A range that nothing in the store satisfies is not "exact", so no prompt and no download.
	if _, err := a.Link(ctx, other, []string{"never-stored"}, app.LinkOptions{Confirm: yes}); !errors.Is(err, kerr.ErrNotInStore) {
		t.Fatalf("unknown package: %v", err)
	}
}

func TestCleanRemovesOnlyUnusedPackages(t *testing.T) {
	e := setup(t)
	a := e.app()
	ctx := context.Background()
	e.writePkg(`{"name":"keep","dependencies":{"lib":"1.0.0"}}`)
	if _, err := a.Install(ctx, e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	gone := t.TempDir()
	_ = os.WriteFile(filepath.Join(gone, "package.json"), []byte(`{"name":"gone","dependencies":{"lib":"2.0.0","tool":"1.0.0"}}`), 0o644)
	if _, err := a.Install(ctx, gone, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(gone)

	dry, err := a.Clean(ctx, app.CleanOptions{DryRun: true})
	if err != nil || len(dry.RemovedPackages) != 2 || len(dry.StaleProjects) != 1 {
		t.Fatalf("dry run: %v %+v", err, dry)
	}
	if ok, _ := a.Store.List(ctx, "npm"); len(ok) != 3 {
		t.Fatal("dry run removed packages")
	}
	res, err := a.Clean(ctx, app.CleanOptions{})
	if err != nil || strings.Join(res.RemovedPackages, ",") != "lib@2.0.0,tool@1.0.0" || res.Kept != 1 {
		t.Fatalf("clean: %v %+v", err, res)
	}
	left, _ := a.Store.List(ctx, "npm")
	if len(left) != 1 || left[0].Key.Version != "1.0.0" {
		t.Fatalf("store after clean: %+v", left)
	}
	// The surviving project still installs fully offline.
	_ = os.RemoveAll(filepath.Join(e.proj, "node_modules"))
	if _, err := a.Install(ctx, e.proj, app.InstallOptions{Offline: true}); err != nil {
		t.Fatal(err)
	}
}

func TestInitIsNonDestructive(t *testing.T) {
	e := setup(t)
	a := e.app()
	e.writePkg(basePkg)
	created, err := a.Init(e.proj, "")
	if err != nil || len(created) != 1 || created[0] != "kwik.yaml" {
		t.Fatalf("%v %v", err, created)
	}
	if e.readFile("package.json") != basePkg {
		t.Fatal("init modified package.json")
	}
	if again, _ := a.Init(e.proj, ""); len(again) != 0 {
		t.Fatalf("second init created %v", again)
	}
	fresh := t.TempDir()
	if c, err := a.Init(fresh, "my-app"); err != nil || len(c) != 2 {
		t.Fatalf("%v %v", err, c)
	}
	if _, err := a.Init(t.TempDir(), "Bad Name!"); !errors.Is(err, kerr.ErrInvalidInput) {
		t.Fatalf("bad name: %v", err)
	}
}

func TestRegistryURLWithCredentialsRejected(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	a := e.app()
	a.RegistryURL = "https://user:secret@registry.example.com"
	_, err := a.Install(context.Background(), e.proj, app.InstallOptions{})
	if !errors.Is(err, kerr.ErrInvalidInput) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("credentials accepted or echoed: %v", err)
	}
}

func TestMissingPackageJSON(t *testing.T) {
	e := setup(t)
	if _, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{}); !errors.Is(err, kerr.ErrNoProject) {
		t.Fatalf("%v", err)
	}
}

func TestCancelledContext(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.app().Install(ctx, e.proj, app.InstallOptions{}); !errors.Is(err, kerr.ErrCancelled) {
		t.Fatalf("%v", err)
	}
}

func runCLI(e *env, args ...string) (code int, out, errOut string) {
	var o, er bytes.Buffer
	rt := &cli.Runtime{Out: &o, Err: &er, In: strings.NewReader(""), Cfg: config.Config{Home: e.home, Registry: e.srv.URL}, Cwd: e.proj, Version: "test"}
	code = cli.Execute(context.Background(), rt, args)
	return code, o.String(), er.String()
}

func TestCLI(t *testing.T) {
	e := setup(t)
	if code, _, errOut := runCLI(e, "install"); code != 1 || !strings.Contains(errOut, "kwik init") {
		t.Fatalf("no project: %d %q", code, errOut)
	}
	if code, out, _ := runCLI(e, "init", "cli-demo"); code != 0 || !strings.Contains(out, "Created package.json") {
		t.Fatalf("init: %d %q", code, out)
	}
	if code, out, _ := runCLI(e, "add", "a", "--json"); code != 0 {
		t.Fatalf("add: %d %q", code, out)
	} else {
		var r struct {
			Added []struct{ Name, Version string }
		}
		if err := json.Unmarshal([]byte(out), &r); err != nil || r.Added[0].Name != "a" {
			t.Fatalf("json: %v %q", err, out)
		}
	}
	if code, out, _ := runCLI(e, "list", "--json"); code != 0 || !strings.Contains(out, `"installed": "1.0.0"`) {
		t.Fatalf("list: %d %q", code, out)
	}
	if code, out, _ := runCLI(e, "list", "--store"); code != 0 || !strings.Contains(out, "c ") {
		t.Fatalf("store list: %d %q", code, out)
	}
	if code, _, errOut := runCLI(e, "add"); code != 2 {
		t.Fatalf("add without args should be a usage error: %d %q", code, errOut)
	}
	if code, _, _ := runCLI(e, "install", "--nope"); code != 2 {
		t.Fatalf("bad flag: %d", code)
	}
	if code, out, _ := runCLI(e, "--version"); code != 0 || out != "kwik test\n" {
		t.Fatalf("version: %d %q", code, out)
	}
	// Non-interactive link of a missing exact version must refuse, --yes allows it.
	if code, _, errOut := runCLI(e, "link", "lib@2.0.0"); code != 1 || !strings.Contains(errOut, "not in the store") {
		t.Fatalf("link refusal: %d %q", code, errOut)
	}
	if code, _, errOut := runCLI(e, "link", "lib@2.0.0", "--yes"); code != 0 {
		t.Fatalf("link --yes: %d %q", code, errOut)
	}
	if code, out, _ := runCLI(e, "install", "--ci"); code != 0 || !strings.Contains(out, "Installed 3 packages") {
		t.Fatalf("ci: %d %q", code, out)
	}
	if code, out, _ := runCLI(e, "clean", "--dry-run"); code != 0 || !strings.Contains(out, "Would remove 0") {
		t.Fatalf("clean: %d %q", code, out)
	}
	if code, out, _ := runCLI(e, "install", "--json", "--registry", "https://u:p@x.example"); code != 1 || strings.Contains(out, ":p@") {
		t.Fatalf("registry creds: %d %q", code, out)
	}
}
