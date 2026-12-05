package cli

import (
	"flag"
	"fmt"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func diffCmd() *Command {
	return &Command{
		Name:  "diff",
		Short: "List files changed since the latest snapshot; optionally zip them",
		Usage: "diff [version] [--zip FILE] [--force]",
		Setup: func(fs *flag.FlagSet) {
			fs.String("zip", "", "write added and modified files to this zip file (paths inside match the project)")
			fs.Bool("force", false, "overwrite the --zip file if it already exists")
		},
		Run: func(c *Call) error {
			if len(c.Args) > 1 {
				return gerr.Wrap(gerr.ErrInvalidInput, "usage: gdrn diff [version] [--zip FILE]")
			}
			opt := app.DiffOptions{ZipPath: c.Str("zip"), Force: c.Bool("force")}
			if len(c.Args) == 1 {
				opt.Version = c.Args[0]
			}
			res, err := c.RT.App.Diff(c.Ctx, c.RT.Cwd, opt)
			if err != nil {
				return err
			}
			if c.Opts.JSON {
				writeJSON(c.RT.Out, res)
				return nil
			}
			if len(res.Withheld) > 0 {
				c.warnColor(ansiYellow, "Note: %d file(s) that look like secrets are never compared or zipped: %v", len(res.Withheld), res.Withheld)
			}
			if res.Total() == 0 {
				c.println("%s", paint(c.outColor(), ansiGreen, fmt.Sprintf("No local changes. The project matches %s@%s.", res.Project, res.Against)))
				if opt.ZipPath != "" {
					c.println("Nothing to zip.")
				}
				return nil
			}
			c.println("Comparing with %s@%s\n", res.Project, res.Against)
			width := 0
			for _, l := range [][]app.FileChange{res.Added, res.Modified, res.Removed} {
				for _, f := range l {
					if len(f.Path) > width {
						width = len(f.Path)
					}
				}
			}
			on := c.outColor()
			show := func(tag, code string, l []app.FileChange, sizes bool) {
				for _, f := range l {
					if sizes {
						// pad first, then color, so escape codes never skew alignment
						c.println("  %s  %s  %s", paint(on, code, tag), paint(on, code, fmt.Sprintf("%-*s", width, f.Path)), humanSize(f.Size))
					} else {
						c.println("  %s  %s", paint(on, code, tag), paint(on, code, f.Path))
					}
				}
			}
			show("A", ansiGreen, res.Added, true)
			show("M", ansiYellow, res.Modified, true)
			show("D", ansiRed, res.Removed, false)
			count := func(n int, label, code string) string {
				s := fmt.Sprintf("%d %s", n, label)
				if n > 0 {
					s = paint(on, code, s)
				}
				return s
			}
			c.println("\n%s, %s, %s", count(len(res.Added), "added", ansiGreen),
				count(len(res.Modified), "modified", ansiYellow), count(len(res.Removed), "removed", ansiRed))
			if opt.ZipPath == "" {
				return nil
			}
			if res.Zip == nil {
				c.println("\nNothing to zip: the only changes are removed files, which cannot be zipped.")
				return nil
			}
			c.println("\n%s", paint(on, ansiGreen, fmt.Sprintf("Zipped %d file(s) (%s) to %s", res.Zip.Files, humanSize(res.Zip.Size), res.Zip.Path)))
			if len(res.Removed) > 0 {
				c.println("Removed files are listed above but are not in the zip.")
			}
			if res.Zip.InsideProject {
				c.warnColor(ansiYellow, "Warning: the zip is inside the project, so the next diff will show it as a new file.\n"+
					"         Write it outside the project, or add its name to .guardianignore.")
			}
			return nil
		},
	}
}
