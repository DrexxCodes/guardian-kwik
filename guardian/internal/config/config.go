// Package config loads and saves Guardian's configuration.
//
//	~/.guardian/config.yaml          global client settings (server, tls)
//	~/.guardian/credentials/<key>.json  tokens, mode 0600 (never in project files)
//	~/.guardian/machines/<key>.json  registered machine id
//	<project>/.guardian/config.yaml  project server and project reference
//	<project>/.guardian/project.yaml project name and id
//
// Environment overrides for CI: GUARDIAN_HOME, GUARDIAN_SERVER, GUARDIAN_TOKEN.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/drexx-technologies/guardian/internal/yamlmini"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// StateDir is the per-project state directory name.
const StateDir = ".guardian"

// Global is the user-level client configuration.
type Global struct {
	Server    string
	TLSVerify bool
}

// LoadGlobal reads <home>/config.yaml. A missing file yields defaults.
func LoadGlobal(home string) (Global, error) {
	g := Global{TLSVerify: true}
	data, err := os.ReadFile(filepath.Join(home, "config.yaml"))
	if os.IsNotExist(err) {
		return g, nil
	}
	if err != nil {
		return g, err
	}
	m, err := yamlmini.Parse(data)
	if err != nil {
		return g, fmt.Errorf("%s: %w", filepath.Join(home, "config.yaml"), err)
	}
	g.Server = yamlmini.String(m, "server")
	g.TLSVerify = yamlmini.Bool(m, true, "tls", "verify")
	return g, nil
}

// SaveGlobal writes <home>/config.yaml.
func SaveGlobal(home string, g Global) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	body := fmt.Sprintf("server: %s\ntls:\n  verify: %t\n", yamlmini.Quote(g.Server), g.TLSVerify)
	return os.WriteFile(filepath.Join(home, "config.yaml"), []byte(body), 0o600)
}

// Project is the per-project configuration. It holds no secrets.
type Project struct {
	Name   string // project.yaml: name
	ID     string // project.yaml: id (set after first push)
	Server string // config.yaml: guardian.server (optional)
	Ref    string // config.yaml: guardian.project (remote project name)
}

// RemoteRef is what to ask the server for: the id if known, else the name.
func (p Project) RemoteRef() string {
	switch {
	case p.ID != "":
		return p.ID
	case p.Ref != "":
		return p.Ref
	}
	return p.Name
}

// FindRoot walks up from start to the directory containing .guardian/project.yaml.
func FindRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, StateDir, "project.yaml")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", gerr.Wrap(gerr.ErrNotInitialized, "run `gdrn init` in your project directory")
		}
		dir = parent
	}
}

// LoadProject reads the project configuration under root.
func LoadProject(root string) (Project, error) {
	var p Project
	data, err := os.ReadFile(filepath.Join(root, StateDir, "project.yaml"))
	if os.IsNotExist(err) {
		return p, gerr.Wrap(gerr.ErrNotInitialized, "run `gdrn init` in your project directory")
	}
	if err != nil {
		return p, err
	}
	m, err := yamlmini.Parse(data)
	if err != nil {
		return p, err
	}
	p.Name, p.ID = yamlmini.String(m, "name"), yamlmini.String(m, "id")
	if cdata, err := os.ReadFile(filepath.Join(root, StateDir, "config.yaml")); err == nil {
		cm, err := yamlmini.Parse(cdata)
		if err != nil {
			return p, err
		}
		p.Server, p.Ref = yamlmini.String(cm, "guardian", "server"), yamlmini.String(cm, "guardian", "project")
	}
	return p, nil
}

// SaveProject writes both project files.
func SaveProject(root string, p Project) error {
	dir := filepath.Join(root, StateDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	proj := fmt.Sprintf("name: %s\n", yamlmini.Quote(p.Name))
	if p.ID != "" {
		proj += fmt.Sprintf("id: %s\n", yamlmini.Quote(p.ID))
	}
	if err := os.WriteFile(filepath.Join(dir, "project.yaml"), []byte(proj), 0o644); err != nil {
		return err
	}
	var sb strings.Builder
	sb.WriteString("guardian:\n")
	if p.Server != "" {
		fmt.Fprintf(&sb, "  server: %s\n", yamlmini.Quote(p.Server))
	}
	ref := p.Ref
	if ref == "" {
		ref = p.Name
	}
	fmt.Fprintf(&sb, "  project: %s\n", yamlmini.Quote(ref))
	return os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(sb.String()), 0o644)
}
