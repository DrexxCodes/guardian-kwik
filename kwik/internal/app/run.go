package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
	"github.com/drexx-technologies/kwik/internal/node"
)

// ExitError carries the exit status of a child process. The CLI exits with
// the same code and prints nothing extra.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("process exited with status %d", e.Code) }

// IO is where a child process reads and writes.
type IO struct {
	In       io.Reader
	Out, Err io.Writer
}

// Environ returns the environment for child processes: the project's
// node_modules/.bin and the project's Node runtime (if kwik.yaml names one)
// are put first on PATH, and npm-style script variables are set.
func (a *App) Environ(dir string, pj *node.PackageJSON, event string) ([]string, error) {
	proj, _, err := lockfile.ReadProjectConfig(dir)
	if err != nil {
		return nil, err
	}
	dirs := []string{filepath.Join(abs(dir), "node_modules", ".bin")}
	if proj.Node != "" {
		m := a.Runtimes()
		v, ok := m.Find(proj.Node)
		if !ok {
			return nil, kerr.Wrap(kerr.ErrRuntimeNotInstalled,
				"kwik.yaml asks for Node %s; run `kwik runtime install %s`", proj.Node, proj.Node)
		}
		dirs = append(dirs, m.BinDir(v))
	}
	var env []string
	oldPath := ""
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.EqualFold(k, "PATH") {
			oldPath = v
			continue
		}
		env = append(env, kv)
	}
	if oldPath != "" {
		dirs = append(dirs, oldPath)
	}
	env = append(env, "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
	if event != "" {
		env = append(env, "KWIK_SCRIPT="+event, "npm_lifecycle_event="+event)
	}
	if pj != nil {
		env = append(env, "npm_package_name="+pj.Name, "npm_package_version="+pj.Version)
	}
	return env, nil
}

// RunScript runs a package.json script, with its pre and post scripts, the
// way npm does. Extra args go to the main script only.
func (a *App) RunScript(ctx context.Context, dir, name string, args []string, io IO) error {
	pj, err := node.Read(dir)
	if err != nil {
		return err
	}
	if _, ok := pj.Scripts[name]; !ok {
		names := make([]string, 0, len(pj.Scripts))
		for n := range pj.Scripts {
			names = append(names, n)
		}
		sort.Strings(names)
		hint := "this project has no scripts"
		if len(names) > 0 {
			hint = "available: " + strings.Join(names, ", ")
		}
		if name == "" {
			return kerr.Wrap(kerr.ErrScriptNotFound, "no script name given (%s)", hint)
		}
		return kerr.Wrap(kerr.ErrScriptNotFound, "%q (%s)", name, hint)
	}
	for _, step := range []struct {
		name string
		args []string
	}{{"pre" + name, nil}, {name, args}, {"post" + name, nil}} {
		script, ok := pj.Scripts[step.name]
		if !ok {
			continue
		}
		env, err := a.Environ(dir, pj, step.name)
		if err != nil {
			return err
		}
		cmd, err := shellCommand(ctx, script, step.args)
		if err != nil {
			return err
		}
		cmd.Dir, cmd.Env = abs(dir), env
		if err := runChild(ctx, cmd, io); err != nil {
			return err
		}
	}
	return nil
}

// Exec runs a binary found in node_modules/.bin, the project runtime or PATH.
func (a *App) Exec(ctx context.Context, dir, bin string, args []string, io IO) error {
	if bin == "" || strings.ContainsAny(bin, `/\`) {
		return kerr.Wrap(kerr.ErrInvalidInput, "name a command, not a path")
	}
	pj, _ := node.Read(dir) // exec also works in a folder without package.json
	env, err := a.Environ(dir, pj, "")
	if err != nil {
		return err
	}
	path, err := lookPath(bin, env)
	if err != nil {
		return kerr.Wrap(kerr.ErrScriptNotFound, "command %q was not found in node_modules/.bin, the project runtime or PATH", bin)
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir, cmd.Env = abs(dir), env
	return runChild(ctx, cmd, io)
}

func lookPath(name string, env []string) (string, error) {
	var pathVar string
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			pathVar = strings.TrimPrefix(kv, "PATH=")
		}
	}
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".cmd", ".exe", ".bat", ""}
	}
	for _, d := range filepath.SplitList(pathVar) {
		for _, ext := range exts {
			p := filepath.Join(d, name+ext)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() && (runtime.GOOS == "windows" || fi.Mode().Perm()&0o111 != 0) {
				return p, nil
			}
		}
	}
	return "", os.ErrNotExist
}

func runChild(ctx context.Context, cmd *exec.Cmd, io IO) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = io.In, io.Out, io.Err
	// On Ctrl-C ask the child to stop politely, then force it.
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ctx.Err() != nil {
			return kerr.Wrap(kerr.ErrCancelled, "interrupted")
		}
		return &ExitError{Code: ee.ExitCode()}
	}
	if err != nil {
		return fmt.Errorf("could not start process: %w", err)
	}
	return nil
}
