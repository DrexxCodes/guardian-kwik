package cli

import (
	"flag"
	"fmt"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func cleanCmd() *Command {
	return &Command{
		Name:  "clean",
		Short: "Free disk space: remove local snapshot archives and leftover temp files",
		Usage: "clean [--keep N] [--dry-run] [--yes]",
		Setup: func(fs *flag.FlagSet) {
			fs.Int("keep", 0, "keep the N newest local snapshot archives")
			fs.Bool("dry-run", false, "show what would be removed and remove nothing")
			fs.Bool("yes", false, "do not ask for confirmation")
		},
		Run: func(c *Call) error {
			if len(c.Args) > 0 {
				return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn clean [--keep N] [--dry-run] [--yes]")
			}
			opt := app.CleanOptions{Keep: c.Int("keep"), DryRun: true}
			plan, err := c.RT.App.Clean(c.RT.Cwd, opt)
			if err != nil {
				return err
			}
			if c.Bool("dry-run") {
				if c.Opts.JSON {
					writeJSON(c.RT.Out, plan)
					return nil
				}
				return printCleanPlan(c, plan, true)
			}
			if len(plan.Items) == 0 {
				if c.Opts.JSON {
					writeJSON(c.RT.Out, plan)
					return nil
				}
				return printCleanPlan(c, plan, false)
			}
			if !c.Opts.JSON {
				if err := printCleanPlan(c, plan, false); err != nil {
					return err
				}
				if !c.Bool("yes") {
					ok, _ := c.confirm(fmt.Sprintf("Remove %d item(s) and free %s?", len(plan.Items), humanSize(plan.Bytes)))
					if !ok {
						return gerr.Wrap(gerr.ErrInvalidInput, "cancelled, nothing was removed")
					}
				}
			} else if !c.Bool("yes") {
				return gerr.Wrap(gerr.ErrInvalidInput, "--json needs --yes (or --dry-run) because there is nobody to ask")
			}
			opt.DryRun = false
			res, err := c.RT.App.Clean(c.RT.Cwd, opt)
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, res)
			} else {
				a, _ := res.Archives()
				t, _ := res.Temps()
				c.println("Removed %d snapshot archive(s) and %d temp item(s), freed %s.", a, t, humanSize(res.Bytes))
			}
			if len(res.Failed) > 0 {
				for _, f := range res.Failed {
					c.warn("Could not remove %s", f)
				}
				return fmt.Errorf("%d item(s) could not be removed (is a push or pull still running?)", len(res.Failed))
			}
			return nil
		},
	}
}

// printCleanPlan shows what clean found. dry is true only for --dry-run: it is
// what decides the wording, because the plan itself is always computed as a
// dry run before the user is asked.
func printCleanPlan(c *Call, p *app.CleanResult, dry bool) error {
	an, ab := p.Archives()
	tn, tb := p.Temps()
	if len(p.Items) == 0 {
		c.println("Nothing to clean in %s.", p.Project)
		if p.Kept > 0 {
			c.println("(%d archive(s) kept because of --keep)", p.Kept)
		}
		if p.Recent > 0 {
			c.println("(%d recent temp item(s) left alone: they may belong to a push or pull that is running)", p.Recent)
		}
		return nil
	}
	c.println("Local files Guardian can rebuild in %s (.guardian)\n", p.Project)
	c.println("  Snapshot archives    %3d   %9s   (a push rebuilds them when needed)", an, humanSize(ab))
	c.println("  Leftover temp files  %3d   %9s   (older than an hour)\n", tn, humanSize(tb))
	for _, it := range p.Items {
		c.println("  %-8s %-14s %9s  %s", it.Kind, it.Name, humanSize(it.Size), localTime(it.Modified))
	}
	if p.Kept > 0 {
		c.println("\n%d newest archive(s) kept (--keep).", p.Kept)
	}
	if p.Recent > 0 {
		c.println("%d recent temp item(s) left alone.", p.Recent)
	}
	if dry {
		c.println("\nWould remove %d item(s), %s. Nothing was removed (--dry-run).", len(p.Items), humanSize(p.Bytes))
	} else {
		c.println("")
	}
	return nil
}
