package e2e

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/internal/cli"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// pushed returns a developer who has pushed the seeded project as 1.0.0.
func pushed(t *testing.T) *dev {
	t.Helper()
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	a.init("demo")
	a.seedNodeProject()
	if _, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.0"}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
	return a
}

func paths(l []app.FileChange) []string {
	out := []string{}
	for _, f := range l {
		out = append(out, f.Path)
	}
	return out
}

// zipContents maps entry name to body.
func zipContents(t *testing.T, p string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(p)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(b)
	}
	return out
}

func TestDiffListsChangesAndZipsAddedAndModified(t *testing.T) {
	a := pushed(t)
	a.write("src/main.ts", "export const x = 2\n", 0o644) // modified
	a.write("src/new.ts", "new\n", 0o644)                 // added
	os.Remove(filepath.Join(a.work, "scripts/dev.sh"))    // removed
	a.write(".env", "SECRET=changed", 0o644)              // ignored by default rules
	a.write("certs/key.pem", "ROTATED", 0o644)            // secret guard: never compared or zipped

	out := filepath.Join(t.TempDir(), "sub", "changes.zip")
	res, err := a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: out})
	if err != nil {
		t.Fatal(err)
	}
	if res.Project != "demo" || res.Against != "1.0.0" {
		t.Fatalf("header: %+v", res)
	}
	if !reflect.DeepEqual(paths(res.Added), []string{"src/new.ts"}) ||
		!reflect.DeepEqual(paths(res.Modified), []string{"src/main.ts"}) ||
		!reflect.DeepEqual(paths(res.Removed), []string{"scripts/dev.sh"}) {
		t.Fatalf("changes: %+v", res)
	}
	if !reflect.DeepEqual(res.Withheld, []string{"certs/key.pem"}) {
		t.Fatalf("withheld: %v", res.Withheld)
	}
	if res.Zip == nil || res.Zip.Files != 2 || res.Zip.InsideProject || res.Zip.Path != out {
		t.Fatalf("zip info: %+v", res.Zip)
	}
	got := zipContents(t, out)
	want := map[string]string{"src/main.ts": "export const x = 2\n", "src/new.ts": "new\n"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("zip contents: %v", got)
	}

	// status and diff agree on how many files changed
	st, _ := a.app.Status(ctx, a.work)
	if st.LocalChanges == nil || *st.LocalChanges != res.Total() {
		t.Fatalf("status %v vs diff %d", st.LocalChanges, res.Total())
	}

	// never clobbers without --force; a folder is refused even with --force
	_, err = a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: out})
	if !errors.Is(err, gerr.ErrInvalidInput) || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("want refusal without force, got %v", err)
	}
	if _, err = a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: out, Force: true}); err != nil {
		t.Fatalf("force overwrite: %v", err)
	}
	if _, err = a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: filepath.Dir(out), Force: true}); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("folder target: %v", err)
	}
	// no temp files left behind
	ents, _ := os.ReadDir(filepath.Dir(out))
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".gdrn-diff-") {
			t.Fatalf("leftover temp file %s", e.Name())
		}
	}
}

func TestDiffZipInsideProjectIsFlaggedAndNeverZippedIntoItself(t *testing.T) {
	a := pushed(t)
	a.write("src/main.ts", "v2\n", 0o644)
	a.write("src/new.ts", "n\n", 0o644)

	res, err := a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: "changes.zip"}) // relative = project folder
	if err != nil || res.Zip == nil || !res.Zip.InsideProject {
		t.Fatalf("first: %+v %v", res, err)
	}
	if res.Zip.Path != filepath.Join(a.work, "changes.zip") {
		t.Fatalf("relative path not resolved against cwd: %s", res.Zip.Path)
	}
	res, err = a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: "changes.zip", Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := zipContents(t, res.Zip.Path); len(got) != 2 || got["changes.zip"] != "" {
		t.Fatalf("zip must not contain itself: %v", got)
	}
	if res.Total() != 2 {
		t.Fatalf("old zip must not be reported as a change: %+v", res)
	}

	// a zip kept under .guardian/ or named in .guardianignore is not flagged
	res, err = a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: ".guardian/out.zip"})
	if err != nil || res.Zip.InsideProject {
		t.Fatalf("state dir: %+v %v", res, err)
	}
}

func TestDiffAgainstVersionAndNoChanges(t *testing.T) {
	a := pushed(t)
	a.write("src/main.ts", "v2\n", 0o644)
	if _, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.1.0"}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "none.zip")
	res, err := a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: out})
	if err != nil || res.Against != "1.1.0" || res.Total() != 0 || res.Zip != nil {
		t.Fatalf("clean: %+v %v", res, err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("no zip should be written when nothing changed")
	}
	if res.Added == nil || res.Modified == nil || res.Removed == nil {
		t.Fatal("lists must be empty, not nil, so --json prints [] not null")
	}

	res, err = a.app.Diff(ctx, a.work, app.DiffOptions{Version: "1.0.0"})
	if err != nil || res.Against != "1.0.0" || !reflect.DeepEqual(paths(res.Modified), []string{"src/main.ts"}) {
		t.Fatalf("against 1.0.0: %+v %v", res, err)
	}
	if _, err = a.app.Diff(ctx, a.work, app.DiffOptions{Version: "9.9.9"}); !errors.Is(err, gerr.ErrSnapshotNotFound) ||
		!strings.Contains(err.Error(), "gdrn snapshots list") {
		t.Fatalf("unknown version: %v", err)
	}
}

func TestDiffOnlyRemovalsWritesNoZip(t *testing.T) {
	a := pushed(t)
	os.Remove(filepath.Join(a.work, "scripts/dev.sh"))
	out := filepath.Join(t.TempDir(), "r.zip")
	res, err := a.app.Diff(ctx, a.work, app.DiffOptions{ZipPath: out})
	if err != nil || res.Zip != nil || len(res.Removed) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("removals alone must not create a zip")
	}
}

func TestDiffBeforeFirstPushExplainsWhatToDo(t *testing.T) {
	e := newEnv(t)
	e.createUser("alice", true)
	a := e.newDev("alice")
	a.connectAndLogin(e, "alice")
	a.init("fresh")
	a.seedNodeProject()
	_, err := a.app.Diff(ctx, a.work, app.DiffOptions{})
	if !errors.Is(err, gerr.ErrProjectNotFound) || !strings.Contains(err.Error(), "gdrn push") {
		t.Fatalf("got %v", err)
	}
}

func TestDiffCommandOutputJSONAndHelp(t *testing.T) {
	a := pushed(t)
	a.write("src/main.ts", "export const x = 2\n", 0o644)
	a.write("src/new.ts", "new\n", 0o644)
	os.Remove(filepath.Join(a.work, "scripts/dev.sh"))

	run := func(args ...string) (string, string, int) {
		var so, se bytes.Buffer
		rt := &cli.Runtime{Out: &so, Err: &se, In: strings.NewReader(""), App: a.app, Cwd: a.work, Version: "test"}
		code := cli.Execute(ctx, rt, args)
		return so.String(), se.String(), code
	}

	so, _, code := run("diff")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, so)
	}
	for _, want := range []string{"Comparing with demo@1.0.0", "A  src/new.ts", "M  src/main.ts", "D  scripts/dev.sh", "1 added, 1 modified, 1 removed"} {
		if !strings.Contains(so, want) {
			t.Fatalf("missing %q in:\n%s", want, so)
		}
	}

	zipPath := filepath.Join(t.TempDir(), "c.zip")
	so, _, code = run("diff", "--zip", zipPath)
	if code != 0 || !strings.Contains(so, "Zipped 2 file(s)") || !strings.Contains(so, "not in the zip") {
		t.Fatalf("zip output (exit %d):\n%s", code, so)
	}
	_, se, code := run("diff", "--zip", zipPath)
	if code != 1 || !strings.Contains(se, "already exists") {
		t.Fatalf("overwrite guard (exit %d): %s", code, se)
	}

	so, _, code = run("diff", "--json")
	var js app.DiffResult
	if code != 0 || json.Unmarshal([]byte(so), &js) != nil || js.Total() != 3 || js.Against != "1.0.0" {
		t.Fatalf("json (exit %d): %s", code, so)
	}

	so, _, code = run("diff", "--help")
	for _, want := range []string{"Usage:", "diff [version] [--zip FILE] [--force]", "--zip", "--force", "--json"} {
		if code != 0 || !strings.Contains(so, want) {
			t.Fatalf("help missing %q:\n%s", want, so)
		}
	}
	so, _, _ = run("--help")
	if !strings.Contains(so, "diff") {
		t.Fatalf("root help must list diff:\n%s", so)
	}
	_, se, code = run("diff", "a", "b")
	if code != 1 || !strings.Contains(se, "usage: gdrn diff") {
		t.Fatalf("too many args (exit %d): %s", code, se)
	}

	so, _, _ = run("status")
	if !strings.Contains(so, "Local Changes: 3") || !strings.Contains(so, "gdrn diff") {
		t.Fatalf("status hint:\n%s", so)
	}
}

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestDiffColors(t *testing.T) {
	a := pushed(t)
	a.write("src/main.ts", "export const x = 2\n", 0o644)
	a.write("src/new.ts", "new\n", 0o644)
	os.Remove(filepath.Join(a.work, "scripts/dev.sh"))
	a.write("certs/key.pem", "ROTATED", 0o644)

	run := func(colorOut, colorErr bool, args ...string) (string, string) {
		var so, se bytes.Buffer
		rt := &cli.Runtime{Out: &so, Err: &se, In: strings.NewReader(""), App: a.app, Cwd: a.work,
			Version: "test", ColorOut: colorOut, ColorErr: colorErr}
		if code := cli.Execute(ctx, rt, args); code != 0 {
			t.Fatalf("exit %d: %s %s", code, so.String(), se.String())
		}
		return so.String(), se.String()
	}
	const green, yellow, red = "\x1b[32m", "\x1b[33m", "\x1b[31m"

	plain, plainErr := run(false, false, "diff")
	if ansiRE.MatchString(plain) || ansiRE.MatchString(plainErr) {
		t.Fatalf("no color expected when not a terminal:\n%q\n%q", plain, plainErr)
	}

	so, se := run(true, true, "diff")
	for _, want := range []string{
		green + "A" + "\x1b[0m", yellow + "M" + "\x1b[0m", red + "D" + "\x1b[0m",
		green + "src/new.ts", yellow + "src/main.ts", red + "scripts/dev.sh",
		green + "1 added", yellow + "1 modified", red + "1 removed",
	} {
		if !strings.Contains(so, want) {
			t.Fatalf("missing %q in %q", want, so)
		}
	}
	if !strings.Contains(se, yellow+"Note:") {
		t.Fatalf("secret note should be yellow on stderr: %q", se)
	}
	// colors add no visible characters: stripping them gives the plain output
	if ansiRE.ReplaceAllString(so, "") != plain || ansiRE.ReplaceAllString(se, "") != plainErr {
		t.Fatalf("stripped color output differs from plain output:\n%q\nvs\n%q", ansiRE.ReplaceAllString(so, ""), plain)
	}

	// --no-color and --json win over a color-capable terminal
	if so, se := run(true, true, "diff", "--no-color"); ansiRE.MatchString(so) || ansiRE.MatchString(se) {
		t.Fatalf("--no-color ignored: %q %q", so, se)
	}
	if so, se := run(true, true, "diff", "--json"); ansiRE.MatchString(so) || ansiRE.MatchString(se) {
		t.Fatalf("--json must never carry color: %q %q", so, se)
	}

	// zero counts are not colored; zip and warning lines are
	zp := filepath.Join(a.work, "c.zip")
	so, se = run(true, true, "diff", "--zip", zp)
	if !strings.Contains(so, green+"Zipped 2 file(s)") || !strings.Contains(se, yellow+"Warning: the zip is inside") {
		t.Fatalf("zip colors:\n%q\n%q", so, se)
	}
	os.Remove(zp)
	a.write("src/main.ts", "export const x = 1\n", 0o644)
	os.Remove(filepath.Join(a.work, "src/new.ts"))
	a.write("scripts/dev.sh", "#!/bin/sh\necho dev\n", 0o755)
	so, _ = run(true, true, "diff")
	if !strings.Contains(so, green+"No local changes.") {
		t.Fatalf("clean message should be green: %q", so)
	}
}
