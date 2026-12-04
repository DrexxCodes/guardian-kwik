package cli

import (
	"flag"
	"strings"

	"github.com/drexx-technologies/kwik/internal/app"
	"github.com/drexx-technologies/kwik/internal/kerr"
)

func rootCommand() *Command {
	return &Command{
		Name:  "kwik",
		Short: "Kwik: a local dependency manager that keeps your project a normal project",
		Sub: []*Command{
			initCmd(), installCmd(), addCmd(), removeCmd(), linkCmd(), runCmd(), execCmd(), runtimeCmd(), listCmd(), cleanCmd(),
		},
	}
}

func initCmd() *Command {
	return &Command{
		Name: "init", Usage: "init [name] [--node 22]", Short: "Create kwik.yaml (and package.json if missing)",
		Setup: func(fs *flag.FlagSet) { fs.String("node", "", "Node.js version this project uses, for example 22") },
		Run: func(c *Call) error {
			a, err := c.app()
			if err != nil {
				return err
			}
			name := ""
			if len(c.Args) > 0 {
				name = c.Args[0]
			}
			created, err := a.Init(c.RT.Cwd, name)
			if err != nil {
				return err
			}
			if v := c.Str("node"); v != "" {
				if err := a.SetProjectNode(c.RT.Cwd, v); err != nil {
					return err
				}
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, map[string]any{"created": created})
				return nil
			}
			if len(created) == 0 {
				c.println("Nothing to do: this project is already set up.")
			}
			for _, f := range created {
				c.println("Created %s", f)
			}
			return nil
		},
	}
}

func installCmd() *Command {
	return &Command{
		Name: "install", Aliases: []string{"i"}, Usage: "install [--ci] [--offline]",
		Short: "Install dependencies into node_modules",
		Setup: func(fs *flag.FlagSet) {
			fs.Bool("ci", false, "install strictly from the lockfile, never resolve new versions")
			fs.Bool("offline", false, "use only packages already in the store")
		},
		Run: func(c *Call) error {
			a, err := c.app()
			if err != nil {
				return err
			}
			res, err := a.Install(c.Ctx, c.RT.Cwd, app.InstallOptions{CI: c.Bool("ci"), Offline: c.Bool("offline")})
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, res)
				return nil
			}
			c.println("Installed %d packages (%d downloaded, %d already up to date, %d removed).",
				res.Packages, res.Downloaded, res.Unchanged, res.Removed)
			if res.LockWritten {
				c.println("Updated kwik.lock")
			}
			return nil
		},
	}
}

func addCmd() *Command {
	return &Command{
		Name: "add", Usage: "add <package[@version]>... [--dev] [--offline]",
		Short: "Add dependencies to package.json and install them",
		Setup: func(fs *flag.FlagSet) {
			fs.Bool("dev", false, "add to devDependencies")
			fs.Bool("offline", false, "use only packages already in the store")
		},
		Run: func(c *Call) error {
			a, err := c.app()
			if err != nil {
				return err
			}
			res, err := a.Add(c.Ctx, c.RT.Cwd, c.Args, app.AddOptions{Dev: c.Bool("dev"), Offline: c.Bool("offline")})
			if err != nil {
				return err
			}
			return renderAdded(c, res)
		},
	}
}

func linkCmd() *Command {
	return &Command{
		Name: "link", Usage: "link <package[@exact-version]>... [--dev] [--yes]",
		Short: "Add dependencies using only the local store (asks before downloading)",
		Setup: func(fs *flag.FlagSet) {
			fs.Bool("dev", false, "add to devDependencies")
			fs.Bool("yes", false, "download a missing exact version without asking")
		},
		Run: func(c *Call) error {
			a, err := c.app()
			if err != nil {
				return err
			}
			res, err := a.Link(c.Ctx, c.RT.Cwd, c.Args, app.LinkOptions{Dev: c.Bool("dev"), Confirm: c.confirm})
			if err != nil {
				return err
			}
			return renderAdded(c, res)
		},
	}
}

func renderAdded(c *Call, res *app.AddResult) error {
	if c.Opts.JSON {
		writeJSON(c.RT.Out, res)
		return nil
	}
	for _, p := range res.Added {
		group := "dependencies"
		if p.Dev {
			group = "devDependencies"
		}
		c.println("Added %s@%s to %s (%s)", p.Name, p.Version, group, p.Spec)
	}
	if res.Install != nil {
		c.println("Installed %d packages (%d downloaded).", res.Install.Packages, res.Install.Downloaded)
	}
	return nil
}

func listCmd() *Command {
	return &Command{
		Name: "list", Aliases: []string{"ls"}, Usage: "list [--store]",
		Short: "List direct dependencies, or the packages in the shared store",
		Setup: func(fs *flag.FlagSet) { fs.Bool("store", false, "list the shared package store instead") },
		Run: func(c *Call) error {
			a, err := c.app()
			if err != nil {
				return err
			}
			if c.Bool("store") {
				entries, err := a.ListStore(c.Ctx)
				if err != nil {
					return err
				}
				if c.Opts.JSON {
					writeJSON(c.RT.Out, entries)
					return nil
				}
				if len(entries) == 0 {
					c.println("The store is empty.")
				}
				for _, e := range entries {
					c.println("%-32s %-12s %5d files  %s", e.Name, e.Version, e.Files, humanSize(e.Size))
				}
				return nil
			}
			entries, err := a.List(c.RT.Cwd)
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, entries)
				return nil
			}
			if len(entries) == 0 {
				c.println("No dependencies.")
			}
			for _, e := range entries {
				tag := ""
				if e.Dev {
					tag = " (dev)"
				}
				state := e.Installed
				if state == "" {
					state = "not installed"
				}
				c.println("%-32s %-14s locked %-10s installed %s%s", e.Name, e.Spec, dash(e.Locked), state, tag)
			}
			return nil
		},
	}
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func cleanCmd() *Command {
	return &Command{
		Name: "clean", Usage: "clean [--dry-run]",
		Short: "Remove store packages that no project uses",
		Setup: func(fs *flag.FlagSet) { fs.Bool("dry-run", false, "show what would be removed") },
		Run: func(c *Call) error {
			a, err := c.app()
			if err != nil {
				return err
			}
			res, err := a.Clean(c.Ctx, app.CleanOptions{DryRun: c.Bool("dry-run")})
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, res)
				return nil
			}
			verb := "Removed"
			if res.DryRun {
				verb = "Would remove"
			}
			c.println("%s %d packages (%s). Kept %d.", verb, len(res.RemovedPackages), humanSize(res.BytesFreed), res.Kept)
			if len(res.StaleProjects) > 0 {
				c.println("Forgot %d projects that no longer exist: %s", len(res.StaleProjects), strings.Join(res.StaleProjects, ", "))
			}
			for _, p := range res.RemovedPackages {
				c.println("  - %s", p)
			}
			return nil
		},
	}
}

func removeCmd() *Command {
	return &Command{
		Name: "remove", Aliases: []string{"rm"}, Usage: "remove <package>... [--offline]",
		Short: "Remove dependencies from package.json and node_modules",
		Setup: func(fs *flag.FlagSet) { fs.Bool("offline", false, "use only packages already in the store") },
		Run: func(c *Call) error {
			a, err := c.app()
			if err != nil {
				return err
			}
			res, err := a.Remove(c.Ctx, c.RT.Cwd, c.Args, c.Bool("offline"))
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, res)
				return nil
			}
			for _, n := range res.Removed {
				c.println("Removed %s", n)
			}
			c.println("node_modules now has %d packages.", res.Install.Packages)
			return nil
		},
	}
}

func (c *Call) childIO() app.IO {
	return app.IO{In: c.RT.In, Out: c.RT.Out, Err: c.RT.Err}
}

func runCmd() *Command {
	return &Command{
		Name: "run", Usage: "run <script> [-- args]", RawArgs: true,
		Short: "Run a package.json script with node_modules/.bin and the project Node on PATH",
		Run: func(c *Call) error {
			if len(c.Args) == 0 {
				return a0(c)
			}
			a, err := c.app()
			if err != nil {
				return err
			}
			return a.RunScript(c.Ctx, c.RT.Cwd, c.Args[0], c.Args[1:], c.childIO())
		},
	}
}

// a0 lists scripts when run is called without a name.
func a0(c *Call) error {
	a, err := c.app()
	if err != nil {
		return err
	}
	return a.RunScript(c.Ctx, c.RT.Cwd, "", nil, c.childIO())
}

func execCmd() *Command {
	return &Command{
		Name: "exec", Usage: "exec <command> [args]", RawArgs: true,
		Short: "Run a command with node_modules/.bin and the project Node on PATH",
		Run: func(c *Call) error {
			if len(c.Args) == 0 {
				return kerr.Wrap(kerr.ErrInvalidInput, "name a command to run")
			}
			a, err := c.app()
			if err != nil {
				return err
			}
			return a.Exec(c.Ctx, c.RT.Cwd, c.Args[0], c.Args[1:], c.childIO())
		},
	}
}

func runtimeCmd() *Command {
	return &Command{
		Name: "runtime", Short: "Manage Node.js runtimes",
		Sub: []*Command{
			{
				Name: "install", Usage: "runtime install <version|lts|latest>", Short: "Download and verify a Node.js runtime",
				Run: func(c *Call) error {
					spec := "lts"
					if len(c.Args) > 0 {
						spec = c.Args[0]
					}
					a, err := c.app()
					if err != nil {
						return err
					}
					c.reporter().Stage("Looking up Node.js " + spec + "...")
					res, err := a.RuntimeInstall(c.Ctx, spec)
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, res)
						return nil
					}
					if res.Downloaded {
						c.println("Installed Node.js %s", res.Version)
					} else {
						c.println("Node.js %s is already installed", res.Version)
					}
					return nil
				},
			},
			{
				Name: "list", Aliases: []string{"ls"}, Usage: "runtime list", Short: "List installed runtimes",
				Run: func(c *Call) error {
					a, err := c.app()
					if err != nil {
						return err
					}
					list, err := a.RuntimeList(c.RT.Cwd)
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, list)
						return nil
					}
					if len(list) == 0 {
						c.println("No runtimes installed. Try `kwik runtime install lts`.")
					}
					for _, r := range list {
						mark := ""
						if r.Active {
							mark = "  (this project)"
						}
						c.println("node %s%s", r.Version, mark)
					}
					return nil
				},
			},
			{
				Name: "use", Usage: "runtime use <version>", Short: "Make this project use an installed Node.js version",
				Run: func(c *Call) error {
					if len(c.Args) != 1 {
						return kerr.Wrap(kerr.ErrInvalidInput, "name one Node.js version, for example `kwik runtime use 22`")
					}
					a, err := c.app()
					if err != nil {
						return err
					}
					spec, err := a.RuntimeUse(c.RT.Cwd, c.Args[0])
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, map[string]string{"node": spec})
						return nil
					}
					c.println("This project now uses Node.js %s (saved in kwik.yaml)", spec)
					return nil
				},
			},
			{
				Name: "remove", Aliases: []string{"rm"}, Usage: "runtime remove <exact-version>", Short: "Delete an installed runtime",
				Run: func(c *Call) error {
					if len(c.Args) != 1 {
						return kerr.Wrap(kerr.ErrInvalidInput, "name one exact version, for example 22.11.0")
					}
					a, err := c.app()
					if err != nil {
						return err
					}
					if err := a.RuntimeRemove(c.Args[0]); err != nil {
						return err
					}
					c.println("Removed Node.js %s", c.Args[0])
					return nil
				},
			},
		},
	}
}
