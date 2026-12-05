package cli

import (
	"flag"

	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func projectsCmd() *Command {
	return &Command{
		Name: "projects", Short: "Manage projects on the server",
		Sub: []*Command{
			{
				Name: "list", Short: "List projects you can access", Usage: "projects list",
				Run: func(c *Call) error {
					conn, err := c.RT.App.Connect(c.project())
					if err != nil {
						return err
					}
					ps, err := conn.Client.ListProjects(c.Ctx)
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, map[string]any{"projects": ps})
						return nil
					}
					for _, p := range ps {
						c.println("%-24s %-4s %s", p.Slug, p.Role, p.ID)
					}
					if len(ps) == 0 {
						c.println("No projects yet. Run `gdrn push` in a project to create one.")
					}
					return nil
				},
			},
			{
				Name: "create", Short: "Create a project", Usage: "projects create <name>",
				Run: func(c *Call) error {
					if len(c.Args) != 1 {
						return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn projects create <name>")
					}
					conn, err := c.RT.App.Connect(c.project())
					if err != nil {
						return err
					}
					p, err := conn.Client.CreateProject(c.Ctx, c.Args[0])
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, p)
						return nil
					}
					c.println("Created project %s (%s).", p.Slug, p.ID)
					return nil
				},
			},
			{
				Name: "delete", Short: "Delete a project and its snapshot records", Usage: "projects delete <name> [--yes]",
				Setup: func(fs *flag.FlagSet) { fs.Bool("yes", false, "skip the confirmation prompt") },
				Run: func(c *Call) error {
					if len(c.Args) != 1 {
						return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn projects delete <name>")
					}
					conn, err := c.RT.App.Connect(c.project())
					if err != nil {
						return err
					}
					if !c.Bool("yes") {
						ok, err := c.confirm("Delete project " + c.Args[0] + " and all its snapshot records?")
						if err != nil || !ok {
							return gerr.Wrap(gerr.ErrInvalidInput, "cancelled")
						}
					}
					if err := conn.Client.DeleteProject(c.Ctx, c.Args[0]); err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, map[string]string{"deleted": c.Args[0]})
						return nil
					}
					c.println("Deleted project %s.", c.Args[0])
					return nil
				},
			},
		},
	}
}
