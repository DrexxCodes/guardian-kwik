package e2e

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func localArchives(t *testing.T, d *dev) []string {
	t.Helper()
	ents, err := os.ReadDir(filepath.Join(d.work, ".guardian", "snapshots"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return names
}

// age makes everything under p look like it was last touched ago ago.
func age(t *testing.T, p string, ago time.Duration) {
	t.Helper()
	when := time.Now().Add(-ago)
	err := filepath.WalkDir(p, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, when, when)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCleanRemovesOnlyWhatCanBeRebuilt(t *testing.T) {
	a := pushed(t)
	a.write("src/main.ts", "export const x = 2\n", 0o644)
	a.mustPush(app.PushOptions{Version: "1.0.1"})
	names := localArchives(t, a)
	if len(names) != 2 {
		t.Fatalf("expected two local archives, got %v", names)
	}
	old, newer := names[0], names[1]
	age(t, filepath.Join(a.work, ".guardian", "snapshots", old), 48*time.Hour)

	// A dry run reports and removes nothing.
	plan, err := a.app.Clean(a.work, app.CleanOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if n, b := plan.Archives(); n != 2 || b <= 0 || plan.Bytes != b || !plan.DryRun {
		t.Fatalf("dry run: %+v", plan)
	}
	if len(localArchives(t, a)) != 2 {
		t.Fatal("a dry run must not remove anything")
	}

	// --keep 1 keeps the newest and removes the older one.
	res, err := a.app.Clean(a.work, app.CleanOptions{Keep: 1})
	if err != nil || len(res.Items) != 1 || res.Kept != 1 || !strings.HasPrefix(old, res.Items[0].Name) {
		t.Fatalf("keep 1: %+v %v", res, err)
	}
	if got := localArchives(t, a); len(got) != 1 || got[0] != newer {
		t.Fatalf("the newest archive should remain, have %v", got)
	}

	// Your files, the project link and the server are untouched.
	res, err = a.app.Clean(a.work, app.CleanOptions{})
	if err != nil || len(res.Items) != 1 || len(res.Failed) != 0 {
		t.Fatalf("clean all: %+v %v", res, err)
	}
	if len(localArchives(t, a)) != 0 {
		t.Fatal("all archives should be gone")
	}
	if a.read("src/main.ts") != "export const x = 2\n" {
		t.Fatal("clean touched a project file")
	}
	if _, err := os.Stat(filepath.Join(a.work, ".guardian", "project.yaml")); err != nil {
		t.Fatalf("project.yaml must stay: %v", err)
	}
	conn, _ := a.app.Connect(config.Project{})
	if list, _ := conn.Client.ListSnapshots(ctx, "demo"); len(list) != 2 {
		t.Fatalf("server versions must be untouched: %v", list)
	}

	// Cleaning twice is fine, and the next push rebuilds what it needs.
	if res, err := a.app.Clean(a.work, app.CleanOptions{}); err != nil || len(res.Items) != 0 {
		t.Fatalf("second clean: %+v %v", res, err)
	}
	a.write("src/main.ts", "export const x = 3\n", 0o644)
	r := a.mustPush(app.PushOptions{Version: "1.0.2"})
	if r.Snapshot.Version != "1.0.2" || len(localArchives(t, a)) != 1 {
		t.Fatalf("push after clean: %+v, archives %v", r.Snapshot, localArchives(t, a))
	}
}

func TestCleanLeavesRecentTempFilesAlone(t *testing.T) {
	a := pushed(t)
	tmp := filepath.Join(a.work, ".guardian", "tmp")
	a.write(".guardian/tmp/restore-old/archive.zip", "old", 0o644)
	a.write(".guardian/tmp/archive-old.zip", "old", 0o644)
	a.write(".guardian/tmp/restore-live/archive.zip", "being downloaded right now", 0o644)
	age(t, filepath.Join(tmp, "restore-old"), 3*time.Hour)
	age(t, filepath.Join(tmp, "archive-old.zip"), 3*time.Hour)

	res, err := a.app.Clean(a.work, app.CleanOptions{Keep: 99}) // keep every archive: only temp is in play
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.Temps(); n != 2 || res.Recent != 1 || len(res.Failed) != 0 {
		t.Fatalf("temp: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(tmp, "restore-live", "archive.zip")); err != nil {
		t.Fatalf("a recent temp folder may belong to a running pull and must stay: %v", err)
	}
	for _, gone := range []string{"restore-old", "archive-old.zip"} {
		if _, err := os.Stat(filepath.Join(tmp, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s should be removed", gone)
		}
	}
	if len(localArchives(t, a)) != 1 {
		t.Fatal("--keep 99 must keep the archive")
	}
}

func TestCleanNeverFollowsSymlinksOrLeavesTheStateFolder(t *testing.T) {
	a := pushed(t)
	outside := t.TempDir()
	precious := filepath.Join(outside, "precious.txt")
	if err := os.WriteFile(precious, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	snaps := filepath.Join(a.work, ".guardian", "snapshots")
	tmp := filepath.Join(a.work, ".guardian", "tmp")
	os.MkdirAll(tmp, 0o755)
	if err := os.Symlink(outside, filepath.Join(snaps, "evil")); err != nil {
		t.Skipf("symlinks not available here: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(tmp, "evil-tmp")); err != nil {
		t.Fatal(err)
	}
	age(t, tmp, 5*time.Hour) // would be stale if it were a real entry

	if _, err := a.app.Clean(a.work, app.CleanOptions{}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(precious); err != nil || string(b) != "keep me" {
		t.Fatalf("clean must never reach through a symlink: %v", err)
	}
	for _, link := range []string{filepath.Join(snaps, "evil"), filepath.Join(tmp, "evil-tmp")} {
		if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("the link itself should be left as it was: %v", err)
		}
	}
}

func TestCleanNeedsAProjectAndSaneOptions(t *testing.T) {
	a := pushed(t)
	if _, err := a.app.Clean(t.TempDir(), app.CleanOptions{}); !errors.Is(err, gerr.ErrNotInitialized) {
		t.Fatalf("outside a project: %v", err)
	}
	if _, err := a.app.Clean(a.work, app.CleanOptions{Keep: -1}); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("negative keep: %v", err)
	}
}

func TestCleanCommand(t *testing.T) {
	a := pushed(t)
	a.write("src/main.ts", "two\n", 0o644)
	a.mustPush(app.PushOptions{Version: "1.0.1"})

	so, _, code := cliRun(a, false, "clean", "--dry-run")
	if code != 0 || !strings.Contains(so, "Would remove 2 item(s)") || !strings.Contains(so, "Nothing was removed (--dry-run)") ||
		!strings.Contains(so, "Snapshot archives") {
		t.Fatalf("dry run (exit %d):\n%s", code, so)
	}
	if len(localArchives(t, a)) != 2 {
		t.Fatal("dry run removed something")
	}
	// Without --yes and nobody to answer, it asks and then does nothing.
	so, se, code := cliRun(a, false, "clean")
	if code != 1 || !strings.Contains(se, "cancelled") || len(localArchives(t, a)) != 2 {
		t.Fatalf("unconfirmed clean (exit %d): %s", code, se)
	}
	if strings.Contains(so, "dry-run") || strings.Contains(so, "Would remove") || !strings.Contains(so, "Snapshot archives") {
		t.Fatalf("the real flow must not talk like a dry run:\n%s", so)
	}
	if !strings.Contains(se, "Remove 2 item(s) and free") {
		t.Fatalf("the question should say what will happen: %s", se)
	}
	// JSON errors are printed on stdout.
	if jo, _, code := cliRun(a, false, "clean", "--json"); code != 1 || !strings.Contains(jo, "--yes") || len(localArchives(t, a)) != 2 {
		t.Fatalf("--json without --yes must refuse and remove nothing (exit %d): %s", code, jo)
	}
	var plan app.CleanResult
	so, _, code = cliRun(a, false, "clean", "--dry-run", "--json")
	if code != 0 || json.Unmarshal([]byte(so), &plan) != nil || len(plan.Items) != 2 || !plan.DryRun {
		t.Fatalf("dry run json (exit %d): %s", code, so)
	}
	so, _, code = cliRun(a, false, "clean", "--keep", "1", "--yes")
	if code != 0 || !strings.Contains(so, "Removed 1 snapshot archive(s) and 0 temp item(s)") || len(localArchives(t, a)) != 1 {
		t.Fatalf("keep 1 (exit %d):\n%s", code, so)
	}
	so, _, code = cliRun(a, false, "clean", "--yes")
	if code != 0 || !strings.Contains(so, "Removed 1 snapshot archive(s)") || len(localArchives(t, a)) != 0 {
		t.Fatalf("clean (exit %d):\n%s", code, so)
	}
	if so, _, code := cliRun(a, false, "clean"); code != 0 || !strings.Contains(so, "Nothing to clean in demo") {
		t.Fatalf("nothing left (exit %d):\n%s", code, so)
	}
	if _, se, code := cliRun(a, false, "clean", "--keep", "-1"); code != 1 || !strings.Contains(se, "--keep") {
		t.Fatalf("negative keep (exit %d): %s", code, se)
	}
	if _, se, code := cliRun(a, false, "clean", "extra"); code != 1 || !strings.Contains(se, "usage: gdrn clean") {
		t.Fatalf("extra args (exit %d): %s", code, se)
	}
	if so, _, _ := cliRun(a, false, "clean", "--help"); !strings.Contains(so, "--keep") || !strings.Contains(so, "--dry-run") || !strings.Contains(so, "--yes") {
		t.Fatalf("help:\n%s", so)
	}
	if so, _, _ := cliRun(a, false, "--help"); !strings.Contains(so, "clean") {
		t.Fatalf("root help lists clean:\n%s", so)
	}
}
