package cli

import (
	"fmt"
	"strings"
)

// ANSI colors. Colour is a convenience only: every colored token is also
// spelled out (A/M/D, "Warning:"), so nothing depends on colour alone.
const (
	ansiReset  = "\x1b[0m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
)

// outColor reports whether stdout output may be colored. It is off for
// --json, --no-color, pipes and files, and when NO_COLOR is set (the
// Runtime flags are decided once in main from those rules).
func (c *Call) outColor() bool { return c.RT.ColorOut && !c.Opts.NoColor && !c.Opts.JSON }

// errColor is the same decision for stderr.
func (c *Call) errColor() bool { return c.RT.ColorErr && !c.Opts.NoColor && !c.Opts.JSON }

func paint(on bool, code, s string) string {
	if !on || s == "" {
		return s
	}
	return code + s + ansiReset
}

// warnColor prints a warning to stderr, colored line by line.
func (c *Call) warnColor(code, format string, args ...any) {
	if c.Opts.JSON {
		return
	}
	lines := strings.Split(fmt.Sprintf(format, args...), "\n")
	for i, l := range lines {
		lines[i] = paint(c.errColor(), code, l)
	}
	fmt.Fprintln(c.RT.Err, strings.Join(lines, "\n"))
}
