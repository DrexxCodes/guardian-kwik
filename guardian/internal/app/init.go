package app

import (
	"os"
	"path/filepath"

	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/internal/ignore"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Init creates .guardian/ in dir. It never overwrites an existing project,
// and writes a default .guardianignore only if none exists.
func (a *App) Init(dir, name, server string) (config.Project, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return config.Project{}, err
	}
	if _, err := os.Stat(filepath.Join(abs, config.StateDir, "project.yaml")); err == nil {
		return config.Project{}, gerr.Wrap(gerr.ErrInvalidInput, "%s is already a Guardian project", abs)
	}
	if name == "" {
		name = filepath.Base(abs)
	}
	pc := config.Project{Name: name}
	if server != "" {
		if pc.Server, err = NormalizeServer(server); err != nil {
			return pc, err
		}
	}
	if err := config.SaveProject(abs, pc); err != nil {
		return pc, err
	}
	ignorePath := filepath.Join(abs, ".guardianignore")
	if _, err := os.Stat(ignorePath); os.IsNotExist(err) {
		if err := os.WriteFile(ignorePath, []byte(ignore.DefaultRules), 0o644); err != nil {
			return pc, err
		}
	}
	return pc, nil
}
