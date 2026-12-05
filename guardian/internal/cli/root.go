// Package cli is gdrn's thin command layer: it parses flags, calls the
// application layer, and renders results (human text or --json).
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// Runtime holds everything commands need from the outside world.
type Runtime struct {
	Out, Err io.Writer
	In       io.Reader
	App      *app.App
	Cwd      string
	Version  string
	// IsTTY reports whether stderr is an interactive terminal.
	IsTTY bool
	// ColorOut and ColorErr say whether stdout and stderr may carry ANSI
	// colors (a terminal that supports them, NO_COLOR not set).
	ColorOut, ColorErr bool
}

// Options are the global flags every command accepts.
type Options struct{ JSON, Quiet, Verbose, NoColor bool }

// Command is a node in the command tree.
type Command struct {
	Name  string
	Short string
	Usage string
	Setup func(fs *flag.FlagSet)
	Run   func(c *Call) error
	Sub   []*Command
}

// Call is the context a command runs with.
type Call struct {
	Ctx   context.Context
	Args  []string
	Flags *flag.FlagSet
	Opts  *Options
	RT    *Runtime
}

// Str returns a string flag value.
func (c *Call) Str(name string) string { return c.Flags.Lookup(name).Value.String() }

// Int returns an integer flag; a malformed value cannot get here because the
// flag package rejects it while parsing.
func (c *Call) Int(name string) int {
	n, _ := strconv.Atoi(c.Flags.Lookup(name).Value.String())
	return n
}

// Bool returns a bool flag value.
func (c *Call) Bool(name string) bool { return c.Flags.Lookup(name).Value.String() == "true" }

// Execute runs gdrn with args and returns the process exit code.
func Execute(ctx context.Context, rt *Runtime, args []string) int {
	root := rootCommand()
	cmd, rest := resolve(root, args)

	if cmd == root && len(rest) > 0 && (rest[0] == "--version" || rest[0] == "-version") {
		fmt.Fprintf(rt.Out, "gdrn %s\n", rt.Version)
		return 0
	}
	fs := flag.NewFlagSet(cmd.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	opts := &Options{}
	fs.BoolVar(&opts.JSON, "json", false, "machine-readable JSON output")
	fs.BoolVar(&opts.Quiet, "quiet", false, "suppress progress output")
	fs.BoolVar(&opts.Verbose, "verbose", false, "show detailed errors")
	fs.BoolVar(&opts.NoColor, "no-color", false, "disable colored output (also honors NO_COLOR)")
	if cmd.Setup != nil {
		cmd.Setup(fs)
	}
	pos, err := parseInterspersed(fs, rest)
	if errors.Is(err, flag.ErrHelp) {
		printHelp(rt.Out, cmd, fs, rootPath(root, cmd))
		return 0
	}
	if err != nil {
		fmt.Fprintf(rt.Err, "Error: %v\n\nRun `gdrn %s --help` for usage.\n", err, rootPath(root, cmd))
		return 2
	}
	if cmd.Run == nil {
		printHelp(rt.Out, cmd, fs, rootPath(root, cmd))
		return 0
	}
	call := &Call{Ctx: ctx, Args: pos, Flags: fs, Opts: opts, RT: rt}
	if err := cmd.Run(call); err != nil {
		reportError(rt, opts, err)
		return 1
	}
	return 0
}

func resolve(root *Command, args []string) (*Command, []string) {
	cur := root
	for len(args) > 0 {
		var next *Command
		for _, s := range cur.Sub {
			if s.Name == args[0] {
				next = s
				break
			}
		}
		if next == nil {
			break
		}
		cur, args = next, args[1:]
	}
	return cur, args
}

func rootPath(root, target *Command) string {
	var walk func(c *Command, path []string) []string
	walk = func(c *Command, path []string) []string {
		if c == target {
			return path
		}
		for _, s := range c.Sub {
			if p := walk(s, append(append([]string{}, path...), s.Name)); p != nil {
				return p
			}
		}
		return nil
	}
	return strings.Join(walk(root, nil), " ")
}

// parseInterspersed allows flags before and after positional arguments.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func printHelp(w io.Writer, cmd *Command, fs *flag.FlagSet, path string) {
	usage := "gdrn"
	if path != "" {
		usage += " " + path
	}
	if cmd.Usage != "" {
		usage = "gdrn " + cmd.Usage
	}
	fmt.Fprintf(w, "%s\n\nUsage:\n  %s\n", cmd.Short, usage)
	if len(cmd.Sub) > 0 {
		fmt.Fprintln(w, "\nCommands:")
		subs := append([]*Command{}, cmd.Sub...)
		sort.SliceStable(subs, func(i, j int) bool { return false })
		for _, s := range subs {
			fmt.Fprintf(w, "  %-12s %s\n", s.Name, s.Short)
		}
	}
	fmt.Fprintln(w, "\nFlags:")
	fs.VisitAll(func(f *flag.Flag) {
		name := "--" + f.Name
		if len(f.Name) == 1 {
			name = "-" + f.Name
		}
		fmt.Fprintf(w, "  %-20s %s\n", name, f.Usage)
	})
}

func reportError(rt *Runtime, opts *Options, err error) {
	if opts.JSON {
		writeJSON(rt.Out, map[string]any{"error": map[string]string{"code": gerr.Code(err), "message": err.Error()}})
		return
	}
	fmt.Fprintf(rt.Err, "Error: %v\n", err)
	if hint := hintFor(err); hint != "" {
		fmt.Fprintf(rt.Err, "%s\n", hint)
	}
	if opts.Verbose {
		fmt.Fprintf(rt.Err, "(code: %s, detail: %#v)\n", gerr.Code(err), err)
	}
}

func hintFor(err error) string {
	switch {
	case errors.Is(err, gerr.ErrAuthenticationRequired):
		return "Hint: run `gdrn login`."
	case errors.Is(err, gerr.ErrNoServer):
		return "Hint: run `gdrn connect <host>` or set GUARDIAN_SERVER."
	case errors.Is(err, gerr.ErrNotInitialized):
		return "Hint: run `gdrn init` in your project directory."
	case errors.Is(err, gerr.ErrServerUnreachable):
		return "Hint: check that the server is running and the address is correct."
	}
	return ""
}
