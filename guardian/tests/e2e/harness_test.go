// Package e2e exercises the whole stack: app layer -> HTTP client -> API ->
// services -> JSON metadata store -> filesystem, with two "developers".
package e2e

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/internal/server"
	"github.com/drexx-technologies/guardian/pkg/client"
	"github.com/drexx-technologies/guardian/pkg/protocol"
)

type env struct {
	t       *testing.T
	srv     *server.Server
	url     string
	dataDir string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	cfg := server.DefaultConfig()
	cfg.DataDir = filepath.Join(dir, "data")
	cfg.PasswordIterations = 1000
	cfg.MaxUploadBytes = 64 << 20
	cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	srv, err := server.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &env{t: t, srv: srv, url: ts.URL, dataDir: cfg.DataDir}
}

func (e *env) createUser(name string, admin bool) {
	e.t.Helper()
	if _, err := e.srv.Auth().CreateUser(context.Background(), name, "password-"+name, admin); err != nil {
		e.t.Fatal(err)
	}
}

// dev is one developer machine: its own Guardian home and working directory.
type dev struct {
	t    *testing.T
	app  *app.App
	home string
	work string
}

func (e *env) newDev(name string) *dev {
	home := e.t.TempDir()
	factory := func(url, token string, insecure bool) protocol.Client {
		return client.New(url, client.Options{Token: token, InsecureSkipTLSVerify: insecure})
	}
	a := app.New(home, "test", func(string) string { return "" }, factory)
	return &dev{t: e.t, app: a, home: home, work: e.t.TempDir()}
}

func (d *dev) connectAndLogin(e *env, user string) {
	d.t.Helper()
	ctx := context.Background()
	if _, err := d.app.ConnectServer(ctx, e.url); err != nil {
		d.t.Fatal(err)
	}
	if _, err := d.app.Login(ctx, config.Project{}, user, "password-"+user, user+"-laptop"); err != nil {
		d.t.Fatal(err)
	}
}

func (d *dev) write(rel, body string, mode os.FileMode) {
	d.t.Helper()
	p := filepath.Join(d.work, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		d.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		d.t.Fatal(err)
	}
}

func (d *dev) read(rel string) string {
	d.t.Helper()
	b, err := os.ReadFile(filepath.Join(d.work, rel))
	if err != nil {
		d.t.Fatal(err)
	}
	return string(b)
}

func (d *dev) init(name string) {
	d.t.Helper()
	if _, err := d.app.Init(d.work, name, ""); err != nil {
		d.t.Fatal(err)
	}
}

func (d *dev) seedNodeProject() {
	d.write("package.json", `{"name":"demo","dependencies":{"react":"19.2.0","zod":"4.0.0"}}`, 0o644)
	d.write("src/main.ts", "export const x = 1\n", 0o644)
	d.write("scripts/dev.sh", "#!/bin/sh\necho dev\n", 0o755)
	d.write("node_modules/react/index.js", "// big dependency", 0o644)
	d.write(".env", "SECRET=top", 0o644)
	d.write("certs/key.pem", "PRIVATE", 0o644)
}
