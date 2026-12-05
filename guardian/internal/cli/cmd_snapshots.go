package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func secretFlag(fs *flag.FlagSet) {
	fs.Bool("include-secrets", false, "include files that look like secrets (.env, keys); off by default")
}

func (c *Call) warnSecrets(withheld, included []string) {
	if len(withheld) > 0 {
		c.warn("Warning: withheld %d file(s) that look like secrets: %v", len(withheld), withheld)
		c.warn("         Use --include-secrets to include them explicitly.")
	}
	if len(included) > 0 {
		c.warn("Warning: including %d secret-looking file(s) because of --include-secrets: %v", len(included), included)
	}
}

func snapshotCmd() *Command {
	return &Command{
		Name: "snapshot", Short: "Create a local snapshot of the project", Usage: "snapshot [--include-secrets]",
		Setup: secretFlag,
		Run: func(c *Call) error {
			c.println("Creating snapshot...\n")
			_, pc, snap, err := c.RT.App.Snapshot(c.Ctx, c.RT.Cwd, app.SnapshotOptions{IncludeSecrets: c.Bool("include-secrets")})
			if err != nil {
				return err
			}
			c.warnSecrets(snap.Withheld, snap.SecretsIncluded)
			if c.Opts.JSON {
				writeJSON(c.RT.Out, map[string]any{
					"project": pc.Name, "manifest_hash": snap.ManifestHash, "archive_hash": snap.ArchiveHash,
					"files": snap.FileCount, "ignored": snap.Ignored, "size": snap.Size, "reused": snap.Reused,
				})
				return nil
			}
			c.println("Project: %s", pc.Name)
			c.println("Files: %s", commas(snap.FileCount))
			c.println("Ignored: %s", commas(snap.Ignored))
			c.println("Size: %s", humanSize(snap.Size))
			c.println("\nSnapshot created:\n%s", snap.ManifestHash)
			c.println("\nRun `gdrn push` to upload this snapshot.")
			return nil
		},
	}
}

func snapshotsCmd() *Command {
	ref := projectRef
	return &Command{
		Name: "snapshots", Short: "List, show and delete server snapshots",
		Sub: []*Command{
			{
				Name: "list", Short: "List snapshots of a project", Usage: "snapshots list [--project P]", Setup: projFlag,
				Run: func(c *Call) error {
					conn, err := c.RT.App.Connect(c.project())
					if err != nil {
						return err
					}
					list, err := conn.Client.ListSnapshots(c.Ctx, ref(c))
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, map[string]any{"snapshots": list})
						return nil
					}
					for _, s := range list {
						line := fmt.Sprintf("%-22s %-6s %5d files  %9s  %s", s.Version, channelTag(s.Channel), s.FileCount, humanSize(s.Size), s.CreatedAt.Local().Format("2006-01-02 15:04"))
						if s.Message != "" {
							line += "  " + oneLine(s.Message, 40)
						}
						c.println("%s", strings.TrimRight(line, " "))
					}
					if len(list) == 0 {
						c.println("No snapshots yet.")
					}
					return nil
				},
			},
			{
				Name: "show", Short: "Show one snapshot", Usage: "snapshots show <version> [--project P]", Setup: projFlag,
				Run: func(c *Call) error {
					if len(c.Args) != 1 {
						return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn snapshots show <version>")
					}
					conn, err := c.RT.App.Connect(c.project())
					if err != nil {
						return err
					}
					s, err := conn.Client.GetSnapshot(c.Ctx, ref(c), c.Args[0])
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, s)
						return nil
					}
					c.println("Version:  %s\nChannel:  %s\nID:       %s\nManifest: %s\nArchive:  %s\nFiles:    %d\nSize:     %s\nCreated:  %s",
						s.Version, orPrime(s.Channel), s.ID, s.ManifestHash, s.ArchiveHash, s.FileCount, humanSize(s.Size), s.CreatedAt.Local().Format("2006-01-02 15:04:05"))
					if s.Message != "" {
						c.println("Message:  %s", s.Message)
					}
					return nil
				},
			},
			{
				Name: "delete", Short: "Delete a snapshot record", Usage: "snapshots delete <version> [--project P] [--yes]",
				Setup: func(fs *flag.FlagSet) { projFlag(fs); fs.Bool("yes", false, "skip the confirmation prompt") },
				Run: func(c *Call) error {
					if len(c.Args) != 1 {
						return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn snapshots delete <version>")
					}
					conn, err := c.RT.App.Connect(c.project())
					if err != nil {
						return err
					}
					s, err := conn.Client.GetSnapshot(c.Ctx, ref(c), c.Args[0])
					if err != nil {
						return err
					}
					if !c.Bool("yes") {
						ok, _ := c.confirm(fmt.Sprintf("Delete snapshot %s?", s.Version))
						if !ok {
							return gerr.Wrap(gerr.ErrInvalidInput, "cancelled")
						}
					}
					if err := conn.Client.DeleteSnapshot(c.Ctx, s.ID); err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, map[string]string{"deleted": s.Version})
						return nil
					}
					c.println("Deleted snapshot %s.", s.Version)
					return nil
				},
			},
		},
	}
}

func orPrime(ch string) string {
	if ch == "" {
		return "prime"
	}
	return ch
}

// channelTag is the short channel label in lists; prime is the quiet default.
func channelTag(ch string) string {
	if ch == "" || ch == "prime" {
		return ""
	}
	return "[" + ch + "]"
}
