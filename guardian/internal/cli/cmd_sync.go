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
		Name: "push", Short: "Snapshot the project and upload it (creator: new version; contributor: submit for review)",
		Usage: "push [--version V] [-m MESSAGE] [--alpha|--beta|--rc|--prime] [--force] [--approve N] [--include-secrets]",
		Setup: func(fs *flag.FlagSet) {
			secretFlag(fs)
			fs.String("version", "", "version number (default: timestamp like 2026.12.01-1530)")
			fs.String("message", "", "note stored with this push; a contributor's note is what the creator reads")
			fs.String("m", "", "same as --message")
			fs.Bool("alpha", false, "mark as an alpha of the version (creates V-alpha). Creator only")
			fs.Bool("beta", false, "mark as a beta of the version (creates V-beta). Creator only")
			fs.Bool("rc", false, "mark as a release candidate (creates V-rc). Creator only")
			fs.Bool("RC", false, "same as --rc")
			fs.Bool("prime", false, "mark as the prime (stable) release of the version number (creates V). Creator only; the default")
			fs.Bool("force", false, "replace a version that already exists; the old one is kept and listed by `gdrn bumped`. Creator only")
			fs.String("approve", "", "accept contribution N (see `gdrn pending`) with this push. Creator only")
		},
		Run: func(c *Call) error {
			channel, err := pushChannel(c)
			if err != nil {
				return err
			}
			msg := c.Str("message")
			if msg == "" {
				msg = c.Str("m")
			}
			rep := c.reporter()
			res, err := c.RT.App.Push(c.Ctx, c.RT.Cwd, app.PushOptions{
				Version: c.Str("version"), Channel: channel, Message: msg, Force: c.Bool("force"),
				Approve: c.Str("approve"), IncludeSecrets: c.Bool("include-secrets"),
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
			if res.Submission != nil {
				sub := res.Submission
				c.println("Submitted for review as contribution #%d.", sub.Seq)
				c.println("Objects: %d uploaded, %d already on server", res.UploadedObjects, res.SkippedObjects)
				if sub.Message == "" {
					c.println("\nTip: add -m \"what changed\" so the creator knows what to look for.")
				}
				c.println("\nThe project creator can see it with `gdrn pending`. It becomes a version only if they approve it.")
				return nil
			}
			snap := res.Snapshot
			if snap.Channel != "" && snap.Channel != "prime" {
				c.println("Version: %s (%s)", snap.Version, snap.Channel)
			} else {
				c.println("Version: %s", snap.Version)
			}
			c.println("Snapshot: %s", snap.ManifestHash)
			c.println("Objects: %d uploaded, %d already on server", res.UploadedObjects, res.SkippedObjects)
			if snap.BumpedRef != "" {
				c.println("\nReplaced the earlier %s. It was kept as bumped #%s (see `gdrn bumped`).", snap.Version, snap.BumpedRef)
			}
			if res.Approved != nil {
				c.println("\nApproved contribution #%d from %s.", res.Approved.Seq, res.Approved.Author)
			}
			c.println("\nPush complete.")
			return nil
		},
	}
}

// pushChannel reads --alpha, --beta, --rc/--RC and --prime; at most one.
func pushChannel(c *Call) (string, error) {
	var set []string
	for _, ch := range []string{"alpha", "beta", "rc", "prime"} {
		if c.Bool(ch) || (ch == "rc" && c.Bool("RC")) {
			set = append(set, ch)
		}
	}
	switch len(set) {
	case 0:
		return "", nil
	case 1:
		return set[0], nil
	}
	return "", gerr.Wrap(gerr.ErrInvalidInput, "pick one of --alpha, --beta, --rc, --prime (got %s)", strings.Join(set, ", "))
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
