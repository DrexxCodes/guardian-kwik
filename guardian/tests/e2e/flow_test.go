package e2e

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
	"github.com/drexx-technologies/guardian/pkg/protocol"
)

var ctx = context.Background()

// The MVP acceptance scenario: Developer A pushes, Developer B pulls.
func TestDeveloperAPushDeveloperBPull(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	e.createUser("bob", true)

	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	a.init("demo")
	a.seedNodeProject()

	res, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.0"}, app.NopReporter{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Snapshot.Version != "1.0.0" || res.Snapshot.FileCount != 4 || res.UploadedObjects != 4 || !res.ArchiveUploaded {
		t.Fatalf("unexpected push result: %+v", res)
	}

	b := e.newDev("bob")
	b.connectAndLogin(e, "bob")
	dest := filepath.Join(b.work, "demo")
	got, err := b.app.Restore(ctx, app.RestoreOptions{Project: "demo", Version: "1.0.0", Dir: dest}, app.NopReporter{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Files != 4 {
		t.Fatalf("restored %d files", got.Files)
	}
	for rel, want := range map[string]string{
		"package.json": `{"name":"demo","dependencies":{"react":"19.2.0","zod":"4.0.0"}}`,
		"src/main.ts":  "export const x = 1\n",
	} {
		b, err := os.ReadFile(filepath.Join(dest, rel))
		if err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", rel, b, err)
		}
	}
	// Windows has no executable bit, so only check it where one exists.
	if fi, err := os.Stat(filepath.Join(dest, "scripts/dev.sh")); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0) {
		t.Fatalf("executable bit lost: %v %v", fi, err)
	}
	// Secrets and ignored directories never travelled.
	for _, rel := range []string{".env", "certs/key.pem", "node_modules"} {
		if _, err := os.Stat(filepath.Join(dest, rel)); err == nil {
			t.Fatalf("%s must not be in the snapshot", rel)
		}
	}
	// The pulled directory is itself a usable Guardian project.
	if _, _, err := b.app.Project(dest); err != nil {
		t.Fatalf("pulled dir is not a project: %v", err)
	}
	// Server never saw the secret content in any stored object.
	assertNoSecretOnServer(t, e.dataDir)
}

func assertNoSecretOnServer(t *testing.T, dataDir string) {
	t.Helper()
	filepath.Walk(dataDir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		for _, secret := range []string{"SECRET=top", "PRIVATE"} {
			if containsBytes(b, secret) {
				t.Errorf("secret %q found in %s", secret, p)
			}
		}
		return nil
	})
}

func containsBytes(b []byte, s string) bool {
	return len(s) > 0 && len(b) >= len(s) && indexOf(string(b), s) >= 0
}

func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}

func TestPushIsIdempotentAndDeduplicates(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	a.init("demo")
	a.seedNodeProject()

	first, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.0"}, app.NopReporter{})
	if err != nil {
		t.Fatal(err)
	}
	// No explicit version and nothing changed: nothing to do.
	again, err := a.app.Push(ctx, a.work, app.PushOptions{}, app.NopReporter{})
	if err != nil || !again.AlreadyPushed || again.Snapshot.ID != first.Snapshot.ID {
		t.Fatalf("expected already pushed: %+v %v", again, err)
	}
	// Change one file: only that object is uploaded, the others deduplicate.
	a.write("src/main.ts", "export const x = 2\n", 0o644)
	second, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.1"}, app.NopReporter{})
	if err != nil {
		t.Fatal(err)
	}
	if second.UploadedObjects != 1 || second.SkippedObjects != 3 {
		t.Fatalf("dedup failed: uploaded %d skipped %d", second.UploadedObjects, second.SkippedObjects)
	}
	// Versions are immutable: reusing a name never touches the old version,
	// the new content gets the next free suffix (-a, then -b).
	a.write("src/main.ts", "export const x = 3\n", 0o644)
	third, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.1"}, app.NopReporter{})
	if err != nil || third.Snapshot.Version != "1.0.1-a" || third.Snapshot.RenamedFrom != "1.0.1" {
		t.Fatalf("want 1.0.1-a renamed from 1.0.1, got %+v %v", third.Snapshot, err)
	}
	a.write("src/main.ts", "export const x = 4\n", 0o644)
	fourth, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.1"}, app.NopReporter{})
	if err != nil || fourth.Snapshot.Version != "1.0.1-b" {
		t.Fatalf("want 1.0.1-b, got %+v %v", fourth.Snapshot, err)
	}
	conn, _ := a.app.Connect(config.Project{})
	old, err := conn.Client.GetSnapshot(ctx, "demo", "1.0.1")
	if err != nil || old.ManifestHash != second.Snapshot.ManifestHash {
		t.Fatalf("the original 1.0.1 must be untouched: %+v %v", old, err)
	}
	// Straight at the API a taken name is renamed too, never an error.
	snap, err := conn.Client.CreateSnapshot(ctx, "demo", models.CreateSnapshotRequest{
		Version: "1.0.1", ArchiveHash: fourth.Snapshot.ArchiveHash,
		Manifest: mustManifest(t, conn.Client, fourth.Snapshot.ID),
	})
	if err != nil || snap.Version != "1.0.1-c" {
		t.Fatalf("want 1.0.1-c, got %+v %v", snap, err)
	}
}

func mustManifest(t *testing.T, c protocol.Client, id string) models.Manifest {
	t.Helper()
	m, err := c.GetManifest(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRestoreNeverSilentlyOverwritesLocalChanges(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	a.init("demo")
	a.seedNodeProject()
	if _, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.0"}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}

	a.write("src/main.ts", "LOCAL WORK IN PROGRESS\n", 0o644)
	opt := app.RestoreOptions{Project: "demo", Version: "1.0.0", Dir: a.work}

	// 1. No confirm callback: refused, file untouched.
	_, err := a.app.Restore(ctx, opt, app.NopReporter{})
	if !errors.Is(err, gerr.ErrLocalModifications) {
		t.Fatalf("want ErrLocalModifications, got %v", err)
	}
	if a.read("src/main.ts") != "LOCAL WORK IN PROGRESS\n" {
		t.Fatal("local file was overwritten without consent")
	}
	// 2. User declines.
	var asked []string
	opt.Confirm = func(c []string) (bool, error) { asked = c; return false, nil }
	if _, err := a.app.Restore(ctx, opt, app.NopReporter{}); !errors.Is(err, gerr.ErrLocalModifications) {
		t.Fatalf("declined restore: %v", err)
	}
	if len(asked) != 1 || asked[0] != "src/main.ts" {
		t.Fatalf("conflict list = %v", asked)
	}
	if a.read("src/main.ts") != "LOCAL WORK IN PROGRESS\n" {
		t.Fatal("file overwritten after decline")
	}
	// 3. User accepts.
	opt.Confirm = func([]string) (bool, error) { return true, nil }
	if _, err := a.app.Restore(ctx, opt, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
	if a.read("src/main.ts") != "export const x = 1\n" {
		t.Fatal("restore did not apply")
	}
	// 4. Force skips the prompt.
	a.write("src/main.ts", "again\n", 0o644)
	opt.Confirm, opt.Force = nil, true
	if _, err := a.app.Restore(ctx, opt, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
	if a.read("src/main.ts") != "export const x = 1\n" {
		t.Fatal("force restore did not apply")
	}
	// Unrelated local files are never deleted.
	a.write("notes.txt", "mine", 0o644)
	opt.Force = true
	a.app.Restore(ctx, opt, app.NopReporter{})
	if a.read("notes.txt") != "mine" {
		t.Fatal("restore deleted an unrelated local file")
	}
}

func TestPullLatestWithoutVersion(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	a.init("demo")
	a.seedNodeProject()
	a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.0"}, app.NopReporter{})
	a.write("src/main.ts", "v2\n", 0o644)
	a.app.Push(ctx, a.work, app.PushOptions{Version: "1.1.0"}, app.NopReporter{})

	dest := filepath.Join(t.TempDir(), "out")
	res, err := a.app.Restore(ctx, app.RestoreOptions{Project: "demo", Dir: dest}, app.NopReporter{})
	if err != nil || res.Version != "1.1.0" {
		t.Fatalf("latest: %+v %v", res, err)
	}
}

func TestStatusCountsLocalChanges(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	a.init("demo")
	a.seedNodeProject()
	a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.0"}, app.NopReporter{})

	st, err := a.app.Status(ctx, a.work)
	if err != nil || !st.Connected || st.LatestSnapshot != "1.0.0" || st.LocalChanges == nil || *st.LocalChanges != 0 {
		t.Fatalf("clean status: %+v %v", st, err)
	}
	a.write("src/main.ts", "changed\n", 0o644)
	a.write("src/new.ts", "new\n", 0o644)
	os.Remove(filepath.Join(a.work, "scripts/dev.sh"))
	st, _ = a.app.Status(ctx, a.work)
	if st.LocalChanges == nil || *st.LocalChanges != 3 {
		t.Fatalf("want 3 changes (1 modified, 1 added, 1 removed): %+v", st)
	}
}

func TestSnapshotWorksOfflineAndStatusDegrades(t *testing.T) {
	d := newEnv(t).newDev("x")
	d.init("offline-demo")
	d.seedNodeProject()
	if _, _, snap, err := d.app.Snapshot(ctx, d.work, app.SnapshotOptions{}); err != nil || snap.FileCount != 4 {
		t.Fatalf("offline snapshot: %v %+v", err, snap)
	}
	st, err := d.app.Status(ctx, d.work)
	if err != nil || st.Connected || st.ConnectionNote == "" {
		t.Fatalf("status should degrade gracefully: %+v %v", st, err)
	}
}
