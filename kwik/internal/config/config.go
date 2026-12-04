// Package config resolves Kwik's home directory and global settings.
//
//	~/.kwik/config.yaml   registry: https://registry.npmjs.org
//	~/.kwik/store/        immutable package store (npm/<name>/<version>)
//	~/.kwik/environments/ records of projects using the store (for clean)
//
// Environment overrides: KWIK_HOME, KWIK_REGISTRY.
package config

import (
	"os"
	"path/filepath"

	"github.com/drexx-technologies/kwik/internal/yamlmini"
)

// DefaultRegistry is the public npm registry.
const DefaultRegistry = "https://registry.npmjs.org"

// DefaultNodeDist is where Node.js runtimes are downloaded from.
const DefaultNodeDist = "https://nodejs.org/dist"

// Config holds resolved global settings.
type Config struct {
	Home     string
	Registry string
	NodeDist string
}

// Load resolves settings from defaults, ~/.kwik/config.yaml and the environment.
func Load(getenv func(string) string, userHome string) (Config, error) {
	c := Config{Home: getenv("KWIK_HOME"), Registry: DefaultRegistry, NodeDist: DefaultNodeDist}
	if c.Home == "" {
		c.Home = filepath.Join(userHome, ".kwik")
	}
	if data, err := os.ReadFile(filepath.Join(c.Home, "config.yaml")); err == nil {
		m, err := yamlmini.Parse(data)
		if err != nil {
			return c, err
		}
		if r := yamlmini.String(m, "registry"); r != "" {
			c.Registry = r
		}
	}
	if r := getenv("KWIK_REGISTRY"); r != "" {
		c.Registry = r
	}
	if d := getenv("KWIK_NODE_DIST"); d != "" {
		c.NodeDist = d
	}
	return c, nil
}

// RuntimesDir holds downloaded language runtimes.
func (c Config) RuntimesDir() string { return filepath.Join(c.Home, "runtimes") }

// StoreDir is the package store root.
func (c Config) StoreDir() string { return filepath.Join(c.Home, "store") }

// EnvironmentsDir holds project usage records.
func (c Config) EnvironmentsDir() string { return filepath.Join(c.Home, "environments") }

// DownloadsDir holds in-flight downloads and staging.
func (c Config) DownloadsDir() string { return filepath.Join(c.Home, "downloads") }
