//go:build !windows

package e2e

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drexx-technologies/kwik/internal/app"
	"github.com/drexx-technologies/kwik/internal/config"
	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/testutil/fakedist"
	"github.com/drexx-technologies/kwik/internal/testutil/fakenpm"
)

func capture() (app.IO, *bytes.Buffer, *bytes.Buffer) {
	var o, e bytes.Buffer
	return app.IO{In: strings.NewReader(""), Out: &o, Err: &e}, &o, &e
}

func (e *env) appWithDist(dist string) *app.App {
	a, err := app.New(config.Config{Home: e.home, Registry: e.srv.URL, NodeDist: dist}, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

func TestRunScriptsUseProjectBinAndArgs(t *testing.T) {
	e := setup(t)
	e.srv.Publish(fakenpm.Pkg{Name: "shtool", Version: "1.0.0",
		Files: map[string]string{"bin/shtool": "#!/bin/sh\necho \"shtool:$*\"\n"}, Bin: map[string]string{"shtool": "bin/shtool"}})
	e.writePkg(`{"name":"demo","version":"2.0.0","scripts":{
		"prebuild":"echo pre","build":"shtool built","postbuild":"echo post",
		"env":"echo $npm_package_name@$npm_package_version/$npm_lifecycle_event",
		"fail":"exit 3"},"dependencies":{"shtool":"1.0.0"}}`)
	a := e.app()
	ctx := context.Background()
	if _, err := a.Install(ctx, e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}

	io, out, _ := capture()
	if err := a.RunScript(ctx, e.proj, "build", []string{"it's", "two words"}, io); err != nil {
		t.Fatal(err)
	}
	want := "pre\nshtool:built it's two words\npost\n"
	if out.String() != want {
		t.Fatalf("output %q, want %q", out.String(), want)
	}

	io, out, _ = capture()
	if err := a.RunScript(ctx, e.proj, "env", nil, io); err != nil || strings.TrimSpace(out.String()) != "demo@2.0.0/env" {
		t.Fatalf("env: %v %q", err, out.String())
	}

	io, _, _ = capture()
	var ee *app.ExitError
	if err := a.RunScript(ctx, e.proj, "fail", nil, io); !errors.As(err, &ee) || ee.Code != 3 {
		t.Fatalf("exit code not propagated: %v", err)
	}

	err := a.RunScript(ctx, e.proj, "nope", nil, io)
	if !errors.Is(err, kerr.ErrScriptNotFound) || !strings.Contains(err.Error(), "available:") {
		t.Fatalf("missing script: %v", err)
	}
}

func TestExec(t *testing.T) {
	e := setup(t)
	e.srv.Publish(fakenpm.Pkg{Name: "shtool", Version: "1.0.0",
		Files: map[string]string{"bin/shtool": "#!/bin/sh\necho \"shtool:$*\"\n"}, Bin: map[string]string{"shtool": "bin/shtool"}})
	e.writePkg(`{"name":"demo","dependencies":{"shtool":"1.0.0"}}`)
	a := e.app()
	ctx := context.Background()
	if _, err := a.Install(ctx, e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	io, out, _ := capture()
	if err := a.Exec(ctx, e.proj, "shtool", []string{"--flag", "x y"}, io); err != nil || out.String() != "shtool:--flag x y\n" {
		t.Fatalf("%v %q", err, out.String())
	}
	if err := a.Exec(ctx, e.proj, "definitely-not-a-command", nil, io); !errors.Is(err, kerr.ErrScriptNotFound) {
		t.Fatalf("missing command: %v", err)
	}
	if err := a.Exec(ctx, e.proj, "../evil", nil, io); !errors.Is(err, kerr.ErrInvalidInput) {
		t.Fatalf("path accepted: %v", err)
	}
}

func TestProjectNodeRuntimeIsUsed(t *testing.T) {
	e := setup(t)
	dist := fakedist.New("22.11.0")
	t.Cleanup(dist.Close)
	a := e.appWithDist(dist.URL)
	ctx := context.Background()
	e.writePkg(`{"name":"demo","scripts":{"which":"node"}}`)

	// kwik.yaml asks for Node 22 but it is not installed yet: clear error, no surprise download.
	if err := a.SetProjectNode(e.proj, "22"); err != nil {
		t.Fatal(err)
	}
	io, out, _ := capture()
	if err := a.RunScript(ctx, e.proj, "which", nil, io); !errors.Is(err, kerr.ErrRuntimeNotInstalled) {
		t.Fatalf("want runtime_not_installed, got %v", err)
	}

	res, err := a.RuntimeInstall(ctx, "22")
	if err != nil || res.Version != "22.11.0" || !res.Downloaded {
		t.Fatalf("%+v %v", res, err)
	}
	if err := a.RunScript(ctx, e.proj, "which", nil, io); err != nil || strings.TrimSpace(out.String()) != "fake-node-v22.11.0" {
		t.Fatalf("project runtime not on PATH: %v %q", err, out.String())
	}
	list, _ := a.RuntimeList(e.proj)
	if len(list) != 1 || !list[0].Active {
		t.Fatalf("list: %+v", list)
	}

	// use: lts is recorded as the concrete version, and unknown versions are refused.
	spec, err := a.RuntimeUse(e.proj, "lts")
	if err != nil || spec != "22.11.0" {
		t.Fatalf("use lts: %q %v", spec, err)
	}
	if !strings.Contains(e.readFile("kwik.yaml"), `node: "22.11.0"`) && !strings.Contains(e.readFile("kwik.yaml"), "node: 22.11.0") {
		t.Fatalf("kwik.yaml: %s", e.readFile("kwik.yaml"))
	}
	if _, err := a.RuntimeUse(e.proj, "18"); !errors.Is(err, kerr.ErrRuntimeNotInstalled) {
		t.Fatalf("use missing: %v", err)
	}
	if err := a.RuntimeRemove("22.11.0"); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveDependency(t *testing.T) {
	e := setup(t)
	e.writePkg(basePkg)
	a := e.app()
	ctx := context.Background()
	if _, err := a.Install(ctx, e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Remove(ctx, e.proj, []string{"nope"}, false); !errors.Is(err, kerr.ErrPackageNotFound) {
		t.Fatalf("unknown dependency: %v", err)
	}
	if !strings.Contains(e.readFile("package.json"), `"b"`) {
		t.Fatal("failed remove changed package.json")
	}
	res, err := a.Remove(ctx, e.proj, []string{"b"}, false)
	if err != nil || res.Install.Removed < 2 {
		t.Fatalf("%v %+v", err, res)
	}
	raw := e.readFile("package.json")
	if strings.Contains(raw, `"b"`) || !strings.Contains(raw, `"a": "^1.0.0"`) || !strings.Contains(raw, `"start": "node index.js"`) {
		t.Fatalf("package.json:\n%s", raw)
	}
	if e.exists("node_modules/b") || e.exists("node_modules/b/node_modules/c") || !e.exists("node_modules/a") || !e.exists("node_modules/c") {
		t.Fatal("node_modules not pruned correctly")
	}
}

func TestCLIRunPassesFlagsThrough(t *testing.T) {
	e := setup(t)
	e.writePkg(`{"name":"demo","scripts":{"show":"echo args:"}}`)
	code, out, errOut := runCLI(e, "run", "show", "--", "--watch", "-x")
	if code != 0 || out != "args: --watch -x\n" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if code, _, errOut := runCLI(e, "run", "missing"); code != 1 || !strings.Contains(errOut, "available: show") {
		t.Fatalf("missing: %d %q", code, errOut)
	}
	e.writePkg(`{"name":"demo","scripts":{"boom":"exit 7"}}`)
	if code, _, errOut := runCLI(e, "run", "boom"); code != 7 || strings.Contains(errOut, "Error") {
		t.Fatalf("exit code: %d %q", code, errOut)
	}
	if code, out, _ := runCLI(e, "runtime", "list"); code != 0 || !strings.Contains(out, "No runtimes installed") {
		t.Fatalf("runtime list: %d %q", code, out)
	}
	_ = os.Remove(filepath.Join(e.proj, "package.json"))
}
