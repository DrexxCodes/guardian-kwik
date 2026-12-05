package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
)

func localTime(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

// oneLine shortens a message for a table cell.
func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "(no message)"
	}
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}

// projectRef is the --project flag or the current project.
func projectRef(c *Call) string {
	if p := c.Str("project"); p != "" {
		return p
	}
	return c.project().RemoteRef()
}

func projFlag(fs *flag.FlagSet) { fs.String("project", "", "project (default: current project)") }

func pendingCmd() *Command {
	list := func(c *Call) error {
		conn, err := c.RT.App.Connect(c.project())
		if err != nil {
			return err
		}
		ref := projectRef(c)
		proj, err := conn.Client.GetProject(c.Ctx, ref)
		if err != nil {
			return err
		}
		subs, err := conn.Client.ListSubmissions(c.Ctx, proj.ID, c.Bool("all"))
		if err != nil {
			return err
		}
		if c.Opts.JSON {
			writeJSON(c.RT.Out, map[string]any{"project": proj.Slug, "role": proj.Role, "submissions": subs})
			return nil
		}
		who := "Pending contributions to"
		if proj.Role != "ctor" {
			who = "Your pending contributions to"
		}
		if c.Bool("all") {
			who = strings.Replace(who, "Pending", "All", 1)
		}
		if len(subs) == 0 {
			c.println("No pending contributions to %s.", proj.Slug)
			return nil
		}
		c.println("%s %s (%d)\n", who, proj.Slug, len(subs))
		c.println("  %3s  %-12s %-16s %5s  %s", "#", "FROM", "WHEN", "FILES", "MESSAGE")
		for _, s := range subs {
			msg := oneLine(s.Message, 50)
			if s.Status != "pending" {
				msg = "[" + s.Status + "] " + msg
			}
			c.println("  %3d  %-12s %-16s %5d  %s", s.Seq, s.Author, localTime(s.CreatedAt), s.FileCount, msg)
		}
		if proj.Role == "ctor" {
			c.println("\nSee one: gdrn pending show <#>    Pull it to review: gdrn pending pull <#>")
		}
		return nil
	}
	resolveSub := func(c *Call, usage string) (models.ProjectResponse, models.SubmissionResponse, *app.Conn, error) {
		if len(c.Args) != 1 {
			return models.ProjectResponse{}, models.SubmissionResponse{}, nil, gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn %s", usage)
		}
		conn, err := c.RT.App.Connect(c.project())
		if err != nil {
			return models.ProjectResponse{}, models.SubmissionResponse{}, nil, err
		}
		proj, err := conn.Client.GetProject(c.Ctx, projectRef(c))
		if err != nil {
			return proj, models.SubmissionResponse{}, nil, err
		}
		sub, err := c.RT.App.FindSubmission(c.Ctx, conn.Client, proj.ID, c.Args[0])
		return proj, sub, conn, err
	}
	return &Command{
		Name: "pending", Short: "See contributions waiting for the creator (show, pull, dismiss)",
		Usage: "pending [--all] [--project P]",
		Setup: func(fs *flag.FlagSet) {
			projFlag(fs)
			fs.Bool("all", false, "include approved and dismissed contributions")
		},
		Run: list,
		Sub: []*Command{
			{
				Name: "show", Short: "Show one contribution with its message", Usage: "pending show <#> [--project P]", Setup: projFlag,
				Run: func(c *Call) error {
					proj, s, _, err := resolveSub(c, "pending show <#>")
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, s)
						return nil
					}
					c.println("Contribution #%d to %s\n", s.Seq, proj.Slug)
					c.println("From:     %s", s.Author)
					c.println("Status:   %s", s.Status)
					c.println("Sent:     %s", localTime(s.CreatedAt))
					if s.BaseVersion != "" {
						c.println("Based on: %s (the newest version when it was sent)", s.BaseVersion)
					}
					if s.ProposedVersion != "" {
						c.println("Suggests: %s", s.ProposedVersion)
					}
					c.println("Files:    %d (%s)", s.FileCount, humanSize(s.Size))
					if s.ApprovedVersion != "" {
						c.println("Approved: as %s by %s", s.ApprovedVersion, s.ResolvedBy)
					} else if s.ResolvedBy != "" {
						c.println("Closed:   by %s", s.ResolvedBy)
					}
					c.println("\nMessage:\n  %s", strings.ReplaceAll(strings.TrimSpace(orNone(s.Message)), "\n", "\n  "))
					if s.Status == "pending" && proj.Role == "ctor" {
						v := s.ProposedVersion
						if v == "" {
							v = "<version>"
						}
						c.println("\nTo review: gdrn pending pull %d --into <folder>   (or without --into to use this folder)", s.Seq)
						c.println("To accept: pull it, then gdrn push --approve %d --version %s", s.Seq, v)
						c.println("To decline: gdrn pending dismiss %d", s.Seq)
					}
					return nil
				},
			},
			{
				Name: "pull", Short: "Download a contribution so you can review it (then push it back to approve)",
				Usage: "pending pull <#> [--into DIR] [--force] [--project P]",
				Setup: func(fs *flag.FlagSet) {
					projFlag(fs)
					restoreFlags(fs)
					fs.String("into", "", "download into this folder instead of the current project folder")
				},
				Run: func(c *Call) error {
					proj, s, _, err := resolveSub(c, "pending pull <#>")
					if err != nil {
						return err
					}
					dir := c.RT.Cwd
					if into := c.Str("into"); into != "" {
						dir = into
						if !filepath.IsAbs(dir) {
							dir = filepath.Join(c.RT.Cwd, dir)
						}
					}
					if err := runRestore(c, app.RestoreOptions{Project: proj.ID, Version: s.ID, Dir: dir}); err != nil {
						return err
					}
					if !c.Opts.JSON && proj.Role == "ctor" && s.Status == "pending" {
						c.println("\nReviewed it and happy? Accept it with:\n  gdrn push --approve %d --version <version>", s.Seq)
					}
					return nil
				},
			},
			{
				Name: "dismiss", Short: "Decline a contribution (a contributor can withdraw their own)", Usage: "pending dismiss <#> [--yes] [--project P]",
				Setup: func(fs *flag.FlagSet) { projFlag(fs); fs.Bool("yes", false, "skip the confirmation prompt") },
				Run: func(c *Call) error {
					_, s, conn, err := resolveSub(c, "pending dismiss <#>")
					if err != nil {
						return err
					}
					if !c.Bool("yes") {
						ok, _ := c.confirm(fmt.Sprintf("Dismiss contribution #%d from %s?", s.Seq, s.Author))
						if !ok {
							return gerr.Wrap(gerr.ErrInvalidInput, "cancelled")
						}
					}
					done, err := conn.Client.DismissSubmission(c.Ctx, s.ID)
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, done)
						return nil
					}
					c.println("Dismissed contribution #%d.", done.Seq)
					return nil
				},
			},
		},
	}
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(no message)"
	}
	return s
}

func bumpedCmd() *Command {
	return &Command{
		Name: "bumped", Short: "List versions replaced by `push --force`, and restore them",
		Usage: "bumped [--all] [--project P]",
		Setup: func(fs *flag.FlagSet) {
			projFlag(fs)
			fs.Bool("all", false, "include bumped versions that were already restored")
		},
		Run: func(c *Call) error {
			conn, err := c.RT.App.Connect(c.project())
			if err != nil {
				return err
			}
			proj, err := conn.Client.GetProject(c.Ctx, projectRef(c))
			if err != nil {
				return err
			}
			list, err := conn.Client.ListBumped(c.Ctx, proj.ID, c.Bool("all"))
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, map[string]any{"project": proj.Slug, "bumped": list})
				return nil
			}
			if len(list) == 0 {
				c.println("No bumped versions in %s. A version is bumped when `gdrn push --force` replaces it.", proj.Slug)
				return nil
			}
			c.println("Bumped versions of %s (replaced with --force)\n", proj.Slug)
			c.println("  %3s  %-18s %-16s %-10s %5s  %s", "#", "VERSION", "BUMPED", "BY", "FILES", "")
			for _, b := range list {
				note := ""
				if b.Restored {
					note = "restored as " + b.RestoredAs
				}
				c.println("  %3d  %-18s %-16s %-10s %5d  %s", b.Seq, b.Version, localTime(b.BumpedAt), b.BumpedBy, b.FileCount, note)
			}
			c.println("\nBring one back: gdrn bumped restore <#> [--version V]")
			return nil
		},
		Sub: []*Command{
			{
				Name: "restore", Short: "Bring a bumped version back (as V-a, V-b, ... or under --version)",
				Usage: "bumped restore <#|version> [--version V] [--project P]",
				Setup: func(fs *flag.FlagSet) {
					projFlag(fs)
					fs.String("version", "", "restore under this version name (default: its old name, or old-a, old-b, ... if that is taken)")
				},
				Run: func(c *Call) error {
					if len(c.Args) != 1 {
						return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn bumped restore <#|version> [--version V]")
					}
					conn, err := c.RT.App.Connect(c.project())
					if err != nil {
						return err
					}
					proj, err := conn.Client.GetProject(c.Ctx, projectRef(c))
					if err != nil {
						return err
					}
					res, err := conn.Client.RestoreBumped(c.Ctx, proj.ID, c.Args[0], c.Str("version"))
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, res)
						return nil
					}
					c.println("Restored bumped #%d (%s) as %s@%s.", res.Bumped.Seq, res.Bumped.Version, proj.Slug, res.Snapshot.Version)
					return nil
				},
			},
		},
	}
}
