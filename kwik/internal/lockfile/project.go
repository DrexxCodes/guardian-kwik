package lockfile

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/yamlmini"
)

// ProjectConfig is kwik.yaml. It is optional: a project without it is still
// a normal project managed through package.json.
type ProjectConfig struct {
	Name            string
	Node            string // runtime.node, informational in v0.1
	Manager         string // packages.manager, "kwik"
	Registry        string // packages.registry, optional override
	GuardianEnabled bool   // recorded, not acted on in v0.1
}

// ConfigFile is the project config filename.
const ConfigFile = "kwik.yaml"

// ReadProjectConfig loads dir/kwik.yaml. A missing file returns defaults.
func ReadProjectConfig(dir string) (ProjectConfig, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, ConfigFile))
	if errors.Is(err, os.ErrNotExist) {
		return ProjectConfig{}, false, nil
	}
	if err != nil {
		return ProjectConfig{}, false, err
	}
	m, err := yamlmini.Parse(data)
	if err != nil {
		return ProjectConfig{}, false, kerr.Wrap(kerr.ErrInvalidInput, "kwik.yaml: %v", err)
	}
	return ProjectConfig{
		Name:            yamlmini.String(m, "name"),
		Node:            yamlmini.String(m, "runtime", "node"),
		Manager:         yamlmini.String(m, "packages", "manager"),
		Registry:        yamlmini.String(m, "packages", "registry"),
		GuardianEnabled: yamlmini.Bool(m, false, "guardian", "enabled"),
	}, true, nil
}

// Render produces kwik.yaml text. It never contains credentials.
func (c ProjectConfig) Render() []byte {
	s := "name: " + yamlmini.Quote(c.Name) + "\n"
	if c.Node != "" {
		s += "runtime:\n  node: " + yamlmini.Quote(c.Node) + "\n"
	}
	s += "packages:\n  manager: kwik\n"
	if c.Registry != "" {
		s += "  registry: " + yamlmini.Quote(c.Registry) + "\n"
	}
	s += "guardian:\n  enabled: false\n"
	return []byte(s)
}
