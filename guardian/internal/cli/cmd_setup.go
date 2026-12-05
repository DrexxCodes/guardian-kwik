package cli

import (
	"flag"
	"os"
	"strings"

	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func initCmd() *Command {
	return &Command{
		Name: "init", Short: "Initialize the current directory as a Guardian project",
		Usage: "init [name] [--server URL]",
		Setup: func(fs *flag.FlagSet) { fs.String("server", "", "Guardian server for this project") },
		Run: func(c *Call) error {
			name := ""
			if len(c.Args) > 0 {
				name = c.Args[0]
			}
			pc, err := c.RT.App.Init(c.RT.Cwd, name, c.Str("server"))
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, map[string]any{"project": pc.Name, "dir": c.RT.Cwd})
				return nil
			}
			c.println("Initialized Guardian project %q.", pc.Name)
			c.println("Created .guardian/ and .guardianignore.")
			c.println("\nNext: `gdrn connect <host>`, `gdrn login`, then `gdrn push`.")
			return nil
		},
	}
}

func connectCmd() *Command {
	return &Command{
		Name: "connect", Short: "Connect to a Guardian server", Usage: "connect <host|url>",
		Run: func(c *Call) error {
			if len(c.Args) != 1 {
				return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn connect <host|url>")
			}
			res, err := c.RT.App.ConnectServer(c.Ctx, c.Args[0])
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, res)
				return nil
			}
			c.println("Connected to %s (server %s).", res.Server, res.Version)
			c.println("Run `gdrn login` to sign in.")
			return nil
		},
	}
}

func loginCmd() *Command {
	return &Command{
		Name: "login", Short: "Sign in to the connected server", Usage: "login [-u username] [--password-stdin]",
		Setup: func(fs *flag.FlagSet) {
			fs.String("u", "", "username (env GUARDIAN_USER)")
			fs.Bool("password-stdin", false, "read the password from stdin (env GUARDIAN_PASSWORD also works)")
			fs.String("machine-name", "", "name for this machine (default: hostname)")
		},
		Run: func(c *Call) error {
			user := c.Str("u")
			if user == "" {
				user = os.Getenv("GUARDIAN_USER")
			}
			var err error
			if user == "" {
				if user, err = c.readLine("Username: "); err != nil {
					return err
				}
			}
			pass := os.Getenv("GUARDIAN_PASSWORD")
			switch {
			case pass != "":
			case c.Bool("password-stdin"):
				if pass, err = c.readLine(""); err != nil {
					return err
				}
			default:
				if pass, err = c.readSecret("Password: "); err != nil {
					return err
				}
			}
			res, err := c.RT.App.Login(c.Ctx, c.project(), user, pass, c.Str("machine-name"))
			if res != nil && err != nil {
				c.warn("Signed in, but machine registration failed: %v", err)
				err = nil
			}
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, res)
				return nil
			}
			c.println("Signed in to %s as %s.", res.Server, res.Username)
			return nil
		},
	}
}

func logoutCmd() *Command {
	return &Command{
		Name: "logout", Short: "Sign out and delete the stored token", Usage: "logout",
		Run: func(c *Call) error {
			srv, err := c.RT.App.Logout(c.Ctx, c.project())
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, map[string]string{"server": srv, "status": "signed_out"})
				return nil
			}
			c.println("Signed out of %s.", srv)
			return nil
		},
	}
}

func statusCmd() *Command {
	return &Command{
		Name: "status", Short: "Show project, server connection and local changes", Usage: "status",
		Run: func(c *Call) error {
			st, err := c.RT.App.Status(c.Ctx, c.RT.Cwd)
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, st)
				return nil
			}
			conn := "connected"
			if !st.Connected {
				conn = "not connected"
				if st.ConnectionNote != "" {
					conn += " (" + strings.TrimSpace(st.ConnectionNote) + ")"
				}
			}
			c.println("Guardian Status\n")
			c.println("Project: %s", st.Project)
			if st.Server != "" {
				c.println("Server: %s", st.Server)
			}
			c.println("Connection: %s", conn)
			switch st.Role {
			case "ctor":
				c.println("Role: creator (ctor)")
			case "ctbr":
				c.println("Role: contributor (ctbr)")
			}
			if st.LatestSnapshot != "" {
				c.println("Latest Snapshot: %s", st.LatestSnapshot)
			}
			if st.PendingContributions != nil && *st.PendingContributions > 0 {
				c.println("Pending Contributions: %d (see `gdrn pending`)", *st.PendingContributions)
			}
			if st.LocalChanges != nil {
				c.println("Local Changes: %d", *st.LocalChanges)
				if *st.LocalChanges > 0 {
					c.println("\nRun `gdrn diff` to see which files changed.")
				}
			}
			return nil
		},
	}
}

func machinesCmd() *Command {
	return &Command{
		Name: "machines", Short: "Registered machines",
		Sub: []*Command{{
			Name: "list", Short: "List your registered machines", Usage: "machines list",
			Run: func(c *Call) error {
				conn, err := c.RT.App.Connect(c.project())
				if err != nil {
					return err
				}
				ms, err := conn.Client.ListMachines(c.Ctx)
				if err != nil {
					return err
				}
				if c.Opts.JSON {
					writeJSON(c.RT.Out, map[string]any{"machines": ms})
					return nil
				}
				for _, m := range ms {
					c.println("%s  %-20s %s/%s  gdrn %s", m.ID, m.Name, m.Platform, m.Architecture, m.GuardianVersion)
				}
				if len(ms) == 0 {
					c.println("No machines registered.")
				}
				return nil
			},
		}},
	}
}
