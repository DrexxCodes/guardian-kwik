// Package app is the client-side application layer. CLI commands call it;
// it talks to a Guardian server only through protocol.Client and never
// touches databases or storage implementations.
package app

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/internal/snapshots"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/protocol"
)

// ClientFactory builds a protocol client for a server.
type ClientFactory func(baseURL, token string, insecureTLS bool) protocol.Client

// Reporter receives progress events. The CLI renders them; tests ignore them.
type Reporter interface {
	Stage(msg string)
	Progress(label string, done, total int64)
}

// NopReporter discards events.
type NopReporter struct{}

// Stage implements Reporter.
func (NopReporter) Stage(string) {}

// Progress implements Reporter.
func (NopReporter) Progress(string, int64, int64) {}

// App holds the client services' shared dependencies.
type App struct {
	Home      string
	Version   string
	Getenv    func(string) string
	NewClient ClientFactory
	Now       func() time.Time
	builder   *snapshots.Builder
}

// New builds an App. home is the Guardian home (normally ~/.guardian).
func New(home, version string, getenv func(string) string, f ClientFactory) *App {
	return &App{Home: home, Version: version, Getenv: getenv, NewClient: f, Now: time.Now, builder: snapshots.NewBuilder()}
}

// Conn is a resolved, authenticated-if-possible server connection.
type Conn struct {
	URL      string
	Token    string
	Insecure bool
	Client   protocol.Client
}

// NormalizeServer turns "host", "host:port" or a URL into a base URL.
// A bare host gets http:// and the default port 8787.
func NormalizeServer(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", gerr.Wrap(gerr.ErrInvalidInput, "server address is empty")
	}
	if !strings.Contains(s, "://") {
		if !strings.Contains(s, ":") {
			s += ":8787"
		}
		s = "http://" + s
	}
	return strings.TrimRight(s, "/"), nil
}

// serverFor picks the server: GUARDIAN_SERVER, then project config, then global.
func (a *App) serverFor(pc config.Project) (string, bool, error) {
	g, err := config.LoadGlobal(a.Home)
	if err != nil {
		return "", false, err
	}
	srv := a.Getenv("GUARDIAN_SERVER")
	if srv == "" {
		srv = pc.Server
	}
	if srv == "" {
		srv = g.Server
	}
	if srv == "" {
		return "", false, gerr.Wrap(gerr.ErrNoServer, "run `gdrn connect <host>`")
	}
	url, err := NormalizeServer(srv)
	return url, !g.TLSVerify, err
}

// Anonymous returns an unauthenticated connection (health checks, login).
func (a *App) Anonymous(pc config.Project) (*Conn, error) {
	url, insecure, err := a.serverFor(pc)
	if err != nil {
		return nil, err
	}
	return &Conn{URL: url, Insecure: insecure, Client: a.NewClient(url, "", insecure)}, nil
}

// Connect returns an authenticated connection: GUARDIAN_TOKEN or the stored login.
func (a *App) Connect(pc config.Project) (*Conn, error) {
	c, err := a.Anonymous(pc)
	if err != nil {
		return nil, err
	}
	token := a.Getenv("GUARDIAN_TOKEN")
	if token == "" {
		creds, err := config.LoadCredentials(a.Home, c.URL)
		if err != nil {
			return nil, err
		}
		token = creds.Token
	}
	c.Token = token
	c.Client = a.NewClient(c.URL, token, c.Insecure)
	return c, nil
}

// Project loads the project at or above dir.
func (a *App) Project(dir string) (root string, pc config.Project, err error) {
	root, err = config.FindRoot(dir)
	if err != nil {
		return "", pc, err
	}
	pc, err = config.LoadProject(root)
	return root, pc, err
}

// Ping checks that the server answers.
func (a *App) Ping(ctx context.Context, c *Conn) error {
	_, err := c.Client.Health(ctx)
	return err
}

type countingReader struct {
	r    io.Reader
	n    int64
	size int64
	rep  Reporter
	name string
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	c.rep.Progress(c.name, c.n, c.size)
	return n, err
}
