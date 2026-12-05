package cli

import (
	"github.com/drexx-technologies/guardian/internal/config"
)

func rootCommand() *Command {
	return &Command{
		Name:  "gdrn",
		Short: "Guardian: local-first code preservation and snapshot sharing (Developed by Drexx Technologies)",
		Usage: "<command> [flags]",
		Sub: []*Command{
			initCmd(), statusCmd(), diffCmd(), cleanCmd(), connectCmd(), loginCmd(), logoutCmd(),
			projectsCmd(), snapshotCmd(), snapshotsCmd(), pushCmd(), pullCmd(), restoreCmd(), pendingCmd(), bumpedCmd(),
			machinesCmd(), serverCmd(),
		},
	}
}

// project loads the current project config, tolerating its absence for
// commands that work anywhere (connect, login).
func (c *Call) project() config.Project {
	_, pc, err := c.RT.App.Project(c.RT.Cwd)
	if err != nil {
		return config.Project{}
	}
	return pc
}
