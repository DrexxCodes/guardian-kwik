package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// humanSize renders bytes as KB/MB/GB.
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

// commas renders 14209 as "14,209".
func commas(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (c *Call) println(format string, args ...any) {
	if c.Opts.JSON {
		return
	}
	fmt.Fprintf(c.RT.Out, format+"\n", args...)
}

func (c *Call) warn(format string, args ...any) {
	if c.Opts.JSON {
		return
	}
	fmt.Fprintf(c.RT.Err, format+"\n", args...)
}

// confirm asks a yes/no question on stdin; the default is no.
func (c *Call) confirm(prompt string) (bool, error) {
	fmt.Fprintf(c.RT.Err, "%s [y/N] ", prompt)
	line, err := bufio.NewReader(c.RT.In).ReadString('\n')
	if err != nil && line == "" {
		return false, nil
	}
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes", nil
}

// readSecret reads a password, hiding input on terminals (via stty).
func (c *Call) readSecret(prompt string) (string, error) {
	fmt.Fprint(c.RT.Err, prompt)
	hidden := false
	if c.RT.IsTTY {
		if f, ok := c.RT.In.(*os.File); ok {
			cmd := exec.Command("stty", "-echo")
			cmd.Stdin = f
			hidden = cmd.Run() == nil
		}
	}
	line, err := bufio.NewReader(c.RT.In).ReadString('\n')
	if hidden {
		cmd := exec.Command("stty", "echo")
		cmd.Stdin = c.RT.In.(*os.File)
		_ = cmd.Run()
		fmt.Fprintln(c.RT.Err)
	}
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (c *Call) readLine(prompt string) (string, error) {
	fmt.Fprint(c.RT.Err, prompt)
	line, err := bufio.NewReader(c.RT.In).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// reporter renders app progress events. It is silent for --quiet and --json.
type reporter struct {
	w     io.Writer
	quiet bool
	tty   bool
	mu    sync.Mutex
	last  time.Time
}

func (c *Call) reporter() *reporter {
	return &reporter{w: c.RT.Err, quiet: c.Opts.Quiet || c.Opts.JSON, tty: c.RT.IsTTY}
}

func (r *reporter) Stage(msg string) {
	if !r.quiet {
		fmt.Fprintln(r.w, msg)
	}
}

func (r *reporter) Progress(label string, done, total int64) {
	if r.quiet || !r.tty || total <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if done < total && time.Since(r.last) < 100*time.Millisecond {
		return
	}
	r.last = time.Now()
	pct := int(done * 100 / total)
	filled := pct / 5
	bar := strings.Repeat("█", filled) + strings.Repeat("░", 20-filled)
	detail := fmt.Sprintf("%d / %d", done, total)
	if label == "archive" || label == "download" {
		detail = humanSize(done) + " / " + humanSize(total)
	}
	fmt.Fprintf(r.w, "\r%s %3d%%  %s ", bar, pct, detail)
	if done >= total {
		fmt.Fprintln(r.w)
	}
}
