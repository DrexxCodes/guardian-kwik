package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/pkg/client"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
	"github.com/drexx-technologies/guardian/pkg/models"
)

func TestUnauthenticatedRequestsAreRejected(t *testing.T) {
	e := newEnv(t)
	c := client.New(e.url, client.Options{})
	if _, err := c.Health(ctx); err != nil {
		t.Fatalf("health is public: %v", err)
	}
	if _, err := c.ListProjects(ctx); !errors.Is(err, gerr.ErrAuthenticationRequired) {
		t.Fatalf("list without token: %v", err)
	}
	bad := client.New(e.url, client.Options{Token: "gdt_forged"})
	if _, err := bad.ListProjects(ctx); !errors.Is(err, gerr.ErrAuthenticationRequired) {
		t.Fatalf("list with forged token: %v", err)
	}
	if err := bad.PutObject(ctx, hashing.Bytes([]byte("x")), strings.NewReader("x"), 1); !errors.Is(err, gerr.ErrAuthenticationRequired) {
		t.Fatalf("upload with forged token: %v", err)
	}
}

func TestRoleEnforcementAcrossUsers(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", false)
	e.createUser("mallory", false)

	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	a.init("private-proj")
	a.seedNodeProject()
	if _, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.0"}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}

	m := e.newDev("mallory")
	m.connectAndLogin(e, "mallory")
	conn, err := m.app.Connect(config.Project{})
	if err != nil {
		t.Fatal(err)
	}
	// Existence of someone else's project is not revealed.
	if _, err := conn.Client.GetProject(ctx, "private-proj"); !errors.Is(err, gerr.ErrProjectNotFound) {
		t.Fatalf("mallory GetProject: %v", err)
	}
	if ps, _ := conn.Client.ListProjects(ctx); len(ps) != 0 {
		t.Fatalf("mallory sees projects: %v", ps)
	}
	if _, err := conn.Client.ListSnapshots(ctx, "private-proj"); !errors.Is(err, gerr.ErrProjectNotFound) {
		t.Fatalf("mallory ListSnapshots: %v", err)
	}
	if _, err := m.app.Restore(ctx, app.RestoreOptions{Project: "private-proj", Dir: m.work}, app.NopReporter{}); !errors.Is(err, gerr.ErrProjectNotFound) {
		t.Fatalf("mallory Restore: %v", err)
	}
	if err := conn.Client.DeleteProject(ctx, "private-proj"); !errors.Is(err, gerr.ErrProjectNotFound) {
		t.Fatalf("mallory DeleteProject: %v", err)
	}
	// Mallory has no push rights anywhere, so she cannot even upload objects.
	if err := conn.Client.PutObject(ctx, hashing.Bytes([]byte("x")), strings.NewReader("x"), 1); !errors.Is(err, gerr.ErrPermissionDenied) {
		t.Fatalf("mallory PutObject: %v", err)
	}
	// Alice's project still exists.
	aconn, _ := a.app.Connect(config.Project{})
	if _, err := aconn.Client.GetProject(ctx, "private-proj"); err != nil {
		t.Fatal(err)
	}
}

func TestServerRejectsTamperedUploads(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	conn, _ := a.app.Connect(config.Project{})
	if _, err := conn.Client.CreateProject(ctx, "p"); err != nil {
		t.Fatal(err)
	}
	// Object whose bytes do not match the claimed hash.
	err := conn.Client.PutObject(ctx, hashing.Bytes([]byte("good")), strings.NewReader("evil"), 4)
	if !errors.Is(err, gerr.ErrIntegrityMismatch) {
		t.Fatalf("tampered object: %v", err)
	}
	// Path-like hash.
	if err := conn.Client.PutObject(ctx, "../../etc/passwd", strings.NewReader("x"), 1); err == nil {
		t.Fatal("path-like hash accepted")
	}
}

func TestSnapshotRegistrationValidation(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	conn, _ := a.app.Connect(config.Project{})
	p, _ := conn.Client.CreateProject(ctx, "p")

	file := models.FileEntry{Path: "a.txt", Hash: hashing.Bytes([]byte("a")), Size: 1, Mode: 0o644}
	archive := hashing.Bytes([]byte("zip"))

	// Objects never uploaded.
	_, err := conn.Client.CreateSnapshot(ctx, p.ID, models.CreateSnapshotRequest{
		Version: "1.0.0", ArchiveHash: archive, Manifest: models.Manifest{Version: 1, Files: []models.FileEntry{file}},
	})
	if !errors.Is(err, gerr.ErrObjectNotFound) {
		t.Fatalf("missing objects: %v", err)
	}
	// Dangerous manifest paths.
	for _, path := range []string{"../escape", "/abs", ".guardian/config.yaml"} {
		bad := file
		bad.Path = path
		_, err := conn.Client.CreateSnapshot(ctx, p.ID, models.CreateSnapshotRequest{
			Version: "1.0.0", ArchiveHash: archive, Manifest: models.Manifest{Version: 1, Files: []models.FileEntry{bad}},
		})
		if !errors.Is(err, gerr.ErrInvalidManifest) {
			t.Fatalf("path %q: %v", path, err)
		}
	}
	// Bad version.
	_, err = conn.Client.CreateSnapshot(ctx, p.ID, models.CreateSnapshotRequest{
		Version: "latest", ArchiveHash: archive, Manifest: models.Manifest{Version: 1, Files: []models.FileEntry{file}},
	})
	if !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("reserved version: %v", err)
	}
}

// A malicious server (or tampered archive) must not be able to write outside
// the destination or smuggle files the manifest does not list.
func TestPullRejectsArchiveThatDisagreesWithManifest(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	conn, _ := a.app.Connect(config.Project{})
	p, _ := conn.Client.CreateProject(ctx, "p")

	good := []byte("hello")
	gh := hashing.Bytes(good)
	if err := conn.Client.PutObject(ctx, gh, bytes.NewReader(good), int64(len(good))); err != nil {
		t.Fatal(err)
	}
	// Archive lists the declared file plus a smuggled one.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("a.txt")
	w.Write(good)
	w2, _ := zw.Create("smuggled.sh")
	w2.Write([]byte("rm -rf /"))
	zw.Close()
	ah := hashing.Bytes(buf.Bytes())
	if err := conn.Client.PutArchive(ctx, ah, bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil {
		t.Fatal(err)
	}
	manifest := models.Manifest{Version: 1, Files: []models.FileEntry{{Path: "a.txt", Hash: gh, Size: 5, Mode: 0o644}}}
	if _, err := conn.Client.CreateSnapshot(ctx, p.ID, models.CreateSnapshotRequest{Version: "1.0.0", ArchiveHash: ah, Manifest: manifest}); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	_, err := a.app.Restore(ctx, app.RestoreOptions{Project: "p", Version: "1.0.0", Dir: dest}, app.NopReporter{})
	if !errors.Is(err, gerr.ErrIntegrityMismatch) {
		t.Fatalf("want integrity mismatch for smuggled file, got %v", err)
	}
	assertNotInstalled(t, dest, "a.txt", "smuggled.sh")
}

func TestPullRejectsTraversalArchive(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	conn, _ := a.app.Connect(config.Project{})
	p, _ := conn.Client.CreateProject(ctx, "p")

	good := []byte("hello")
	gh := hashing.Bytes(good)
	conn.Client.PutObject(ctx, gh, bytes.NewReader(good), 5)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("a.txt")
	w.Write(good)
	w3, _ := zw.CreateHeader(&zip.FileHeader{Name: "../../evil.txt"})
	w3.Write([]byte("pwn"))
	zw.Close()
	ah := hashing.Bytes(buf.Bytes())
	conn.Client.PutArchive(ctx, ah, bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	manifest := models.Manifest{Version: 1, Files: []models.FileEntry{{Path: "a.txt", Hash: gh, Size: 5, Mode: 0o644}}}
	conn.Client.CreateSnapshot(ctx, p.ID, models.CreateSnapshotRequest{Version: "1.0.0", ArchiveHash: ah, Manifest: manifest})

	dest := t.TempDir() + "/out"
	_, err := a.app.Restore(ctx, app.RestoreOptions{Project: "p", Version: "1.0.0", Dir: dest}, app.NopReporter{})
	if !errors.Is(err, gerr.ErrUnsafeArchive) {
		t.Fatalf("want ErrUnsafeArchive, got %v", err)
	}
	assertNotInstalled(t, dest, "a.txt")
}

func TestAPIErrorsUseJSONEnvelopeAndHideInternals(t *testing.T) {
	e := newEnv(t)
	resp, err := http.Get(e.url + "/v1/nope")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body models.ErrorBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != 404 || body.Error.Code == "" {
		t.Fatalf("status %d body %+v err %v", resp.StatusCode, body, err)
	}
	// Login errors do not reveal whether the user exists.
	e.createUser("alice", false)
	c := client.New(e.url, client.Options{})
	_, e1 := c.Login(context.Background(), models.LoginRequest{Username: "alice", Password: "wrong-password"})
	_, e2 := c.Login(context.Background(), models.LoginRequest{Username: "nobody", Password: "wrong-password"})
	if e1 == nil || e2 == nil || e1.Error() != e2.Error() {
		t.Fatalf("login errors differ: %v vs %v", e1, e2)
	}
}

func assertNotInstalled(t *testing.T, dest string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		if _, err := osStat(dest + "/" + rel); err == nil {
			t.Errorf("%s was installed despite the failure", rel)
		}
	}
	if _, err := osStat(dest + "/../evil.txt"); err == nil {
		t.Error("traversal wrote outside the destination")
	}
}
