// Package cli is kwik's thin command layer: it parses flags, calls the
// application layer, and renders results (human text or --json).
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/drexx-technologies/kwik/internal/app"
	"github.com/drexx-technologies/kwik/internal/config"
	"github.com/drexx-technologies/kwik/internal/kerr"
)

// Runtime holds everything commands need from the outside world.
type Runtime struct {
	Out, Err io.Writer
	In       io.Reader
	Cfg      config.Config
	Cwd      string
	Version  string
	IsTTY    bool
}

// Options are the global flags every command accepts.
type Options struct {
	JSON, Quiet, Verbose bool
	Registry             string
}

// Command is a node in the command tree.
type Command struct {
	Name    string
	Aliases []string
	Short   string
	Usage   string
	Setup   func(fs *flag.FlagSet)
	Run     func(c *Call) error
	Sub     []*Command
	// RawArgs stops flag parsing at the first positional argument, so
	// everything after it goes to the child process untouched.
	RawArgs bool
}

// Call is the context a command runs with.
type Call struct {
	Ctx   context.Context
	Args  []string
	Flags *flag.FlagSet
	Opts  *Options
	RT    *Runtime
}

// Bool returns a bool flag value.
func (c *Call) Bool(name string) bool { return c.Flags.Lookup(name).Value.String() == "true" }

// Str returns a string flag value.
func (c *Call) Str(name string) string { return c.Flags.Lookup(name).Value.String() }

// app builds the application layer for this call.
func (c *Call) app() (*app.App, error) {
	a, err := app.New(c.RT.Cfg, c.reporter())
	if err != nil {
		return nil, err
	}
	a.RegistryURL = c.Opts.Registry
	return a, nil
}

// Execute runs kwik with args and returns the process exit code.
func Execute(ctx context.Context, rt *Runtime, args []string) int {
	root := rootCommand()
	cmd, rest := resolve(root, args)
	if cmd == root && len(rest) > 0 && (rest[0] == "--version" || rest[0] == "-version") {
		fmt.Fprintf(rt.Out, "kwik %s\n", rt.Version)
		return 0
	}
	fs := flag.NewFlagSet(cmd.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	opts := &Options{}
	fs.BoolVar(&opts.JSON, "json", false, "machine-readable JSON output")
	fs.BoolVar(&opts.Quiet, "quiet", false, "suppress progress output")
	fs.BoolVar(&opts.Verbose, "verbose", false, "show detailed errors")
	fs.StringVar(&opts.Registry, "registry", "", "npm registry URL (overrides config)")
	if cmd.Setup != nil {
		cmd.Setup(fs)
	}
	var pos []string
	var err error
	if cmd.RawArgs {
		if err = fs.Parse(rest); err == nil {
			pos = fs.Args()
			if len(pos) > 1 && pos[1] == "--" {
				pos = append([]string{pos[0]}, pos[2:]...)
			}
		}
	} else {
		pos, err = parseInterspersed(fs, rest)
	}
	if errors.Is(err, flag.ErrHelp) {
		printHelp(rt.Out, root, cmd, fs)
		return 0
	}
	if err != nil {
		fmt.Fprintf(rt.Err, "Error: %v\n\nRun `kwik %s --help` for usage.\n", err, cmd.Name)
		return 2
	}
	if cmd.Run == nil {
		printHelp(rt.Out, root, cmd, fs)
		return 0
	}
	call := &Call{Ctx: ctx, Args: pos, Flags: fs, Opts: opts, RT: rt}
	if err := cmd.Run(call); err != nil {
		var ee *app.ExitError
		if errors.As(err, &ee) {
			return ee.Code
		}
		reportError(rt, opts, err)
		if errors.Is(err, kerr.ErrInvalidInput) && strings.Contains(err.Error(), "name at least one") {
			return 2
		}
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
			}
			for _, al := range s.Aliases {
				if al == args[0] {
					next = s
				}
			}
		}
		if next == nil {
			break
		}
		cur, args = next, args[1:]
	}
	return cur, args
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

func printHelp(w io.Writer, root, cmd *Command, fs *flag.FlagSet) {
	usage := "kwik"
	if cmd != root {
		usage = "kwik " + cmd.Name
	}
	if cmd.Usage != "" {
		usage = "kwik " + cmd.Usage
	}
	fmt.Fprintf(w, "%s\n\nUsage:\n  %s\n", cmd.Short, usage)
	if len(cmd.Sub) > 0 {
		fmt.Fprintln(w, "\nCommands:")
		for _, s := range cmd.Sub {
			fmt.Fprintf(w, "  %-10s %s\n", s.Name, s.Short)
		}
	}
	fmt.Fprintln(w, "\nFlags:")
	fs.VisitAll(func(f *flag.Flag) { fmt.Fprintf(w, "  --%-12s %s\n", f.Name, f.Usage) })
}

func reportError(rt *Runtime, opts *Options, err error) {
	if opts.JSON {
		writeJSON(rt.Out, map[string]any{"error": map[string]string{"code": kerr.Code(err), "message": err.Error()}})
		return
	}
	fmt.Fprintf(rt.Err, "Error: %v\n", err)
	if h := hintFor(err); h != "" {
		fmt.Fprintln(rt.Err, h)
	}
	if opts.Verbose {
		fmt.Fprintf(rt.Err, "(code: %s)\n", kerr.Code(err))
	}
}

func hintFor(err error) string {
	switch {
	case errors.Is(err, kerr.ErrNoProject):
		return "Hint: run `kwik init` in your project directory."
	case errors.Is(err, kerr.ErrLockOutOfDate):
		return "Hint: run `kwik install` and commit the updated kwik.lock."
	case errors.Is(err, kerr.ErrNotInStore), errors.Is(err, kerr.ErrOffline):
		return "Hint: run again without --offline, or `kwik link name@version` to fetch it once."
	case errors.Is(err, kerr.ErrRegistryUnavailable):
		return "Hint: check your network or --registry, or use --offline with packages already in the store."
	case errors.Is(err, kerr.ErrRuntimeNotInstalled):
		return "Hint: run `kwik runtime install <version>` (for example `kwik runtime install 22`)."
	case errors.Is(err, kerr.ErrScriptNotFound):
		return "Hint: scripts live in the \"scripts\" section of package.json."
	case errors.Is(err, kerr.ErrIntegrityMismatch):
		return "Hint: the download did not match its checksum and was discarded. Nothing was installed from it."
	}
	return ""
}
