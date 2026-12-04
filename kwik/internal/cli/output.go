package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTP"[exp])
}

func (c *Call) println(format string, args ...any) {
	if c.Opts.JSON {
		return
	}
	fmt.Fprintf(c.RT.Out, format+"\n", args...)
}

// confirm asks a yes/no question; the default is no. Without a terminal it
// returns false so scripts never block or download by accident.
func (c *Call) confirm(prompt string) (bool, error) {
	if c.Bool("yes") {
		return true, nil
	}
	if !c.RT.IsTTY {
		return false, nil
	}
	fmt.Fprintf(c.RT.Err, "%s [y/N] ", prompt)
	line, err := bufio.NewReader(c.RT.In).ReadString('\n')
	if err != nil && line == "" {
		return false, nil
	}
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes", nil
}

type reporter struct {
	w     io.Writer
	quiet bool
	json  bool
}

func (c *Call) reporter() *reporter {
	return &reporter{w: c.RT.Err, quiet: c.Opts.Quiet || c.Opts.JSON, json: c.Opts.JSON}
}

func (r *reporter) Stage(msg string) {
	if !r.quiet {
		fmt.Fprintln(r.w, msg)
	}
}

func (r *reporter) Warn(msg string) {
	if !r.json {
		fmt.Fprintln(r.w, "warning: "+msg)
	}
}
