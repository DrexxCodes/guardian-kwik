package cli

import (
	"flag"
	"path/filepath"
	"strings"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func pushCmd() *Command {
	return &Command{
		Name: "push", Short: "Snapshot the project and upload it to the server", Usage: "push [--version V] [--include-secrets]",
		Setup: func(fs *flag.FlagSet) {
			secretFlag(fs)
			fs.String("version", "", "snapshot version (default: timestamp like 2026.12.01-1530)")
		},
		Run: func(c *Call) error {
			rep := c.reporter()
			res, err := c.RT.App.Push(c.Ctx, c.RT.Cwd, app.PushOptions{
				Version: c.Str("version"), IncludeSecrets: c.Bool("include-secrets"),
			}, rep)
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, res)
				return nil
			}
			if res.AlreadyPushed {
				c.println("\nNothing changed. Snapshot %s already has identical content.", res.Snapshot.Version)
				return nil
			}
			c.println("\nProject: %s", res.Project)
			c.println("Version: %s", res.Snapshot.Version)
			c.println("Snapshot: %s", res.Snapshot.ManifestHash)
			c.println("Objects: %d uploaded, %d already on server", res.UploadedObjects, res.SkippedObjects)
			c.println("\nPush complete.")
			return nil
		},
	}
}

func restoreFlags(fs *flag.FlagSet) {
	fs.Bool("force", false, "overwrite locally modified files without asking")
}

func runRestore(c *Call, opt app.RestoreOptions) error {
	opt.Force = c.Bool("force")
	opt.Confirm = func(conflicts []string) (bool, error) {
		c.warn("Local modifications detected.\n\nRestore may overwrite:")
		for _, p := range conflicts {
			c.warn("  %s", p)
		}
		c.warn("")
		return c.confirm("Continue?")
	}
	res, err := c.RT.App.Restore(c.Ctx, opt, c.reporter())
	if err != nil {
		return err
	}
	if c.Opts.JSON {
		writeJSON(c.RT.Out, res)
		return nil
	}
	c.println("\nRestored %s@%s: %d files into %s", res.Project, res.Version, res.Files, res.Dir)
	return nil
}

func pullCmd() *Command {
	return &Command{
		Name: "pull", Short: "Download a snapshot (latest of this project, or name@version)", Usage: "pull [name@version] [--into DIR]",
		Setup: func(fs *flag.FlagSet) {
			restoreFlags(fs)
			fs.String("into", "", "destination directory (default: ./<name> for name@version)")
		},
		Run: func(c *Call) error {
			if len(c.Args) > 1 {
				return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn pull [name@version]")
			}
			if len(c.Args) == 0 {
				_, pc, err := c.RT.App.Project(c.RT.Cwd)
				if err != nil {
					return err
				}
				return runRestore(c, app.RestoreOptions{Project: pc.RemoteRef(), Dir: c.RT.Cwd})
			}
			name, version, _ := strings.Cut(c.Args[0], "@")
			if name == "" {
				return gerr.Wrap(gerr.ErrInvalidInput, "expected name@version")
			}
			dir := c.Str("into")
			if dir == "" {
				dir = filepath.Join(c.RT.Cwd, name)
			}
			return runRestore(c, app.RestoreOptions{Project: name, Version: version, Dir: dir})
		},
	}
}

func restoreCmd() *Command {
	return &Command{
		Name: "restore", Short: "Restore a version of the current project into this directory", Usage: "restore <version> [--force]",
		Setup: restoreFlags,
		Run: func(c *Call) error {
			if len(c.Args) != 1 {
				return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn restore <version> [--force]")
			}
			_, pc, err := c.RT.App.Project(c.RT.Cwd)
			if err != nil {
				return err
			}
			return runRestore(c, app.RestoreOptions{Project: pc.RemoteRef(), Version: c.Args[0], Dir: c.RT.Cwd})
		},
	}
}
