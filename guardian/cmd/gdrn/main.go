// Command gdrn is the Guardian command line interface.
package main

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/internal/cli"
	"github.com/drexx-technologies/guardian/internal/version"
	"github.com/drexx-technologies/guardian/pkg/client"
	"github.com/drexx-technologies/guardian/pkg/protocol"
)

func main() {
	home := os.Getenv("GUARDIAN_HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			h = "."
		}
		home = filepath.Join(h, ".guardian")
	}
	cwd, _ := os.Getwd()
	factory := func(url, token string, insecure bool) protocol.Client {
		return client.New(url, client.Options{Token: token, InsecureSkipTLSVerify: insecure, UserAgent: "gdrn/" + version.Version})
	}
	rt := &cli.Runtime{
		Out: os.Stdout, Err: os.Stderr, In: os.Stdin, Cwd: cwd, Version: version.Version,
		App:   app.New(home, version.Version, os.Getenv, factory),
		IsTTY: isTTY(os.Stderr),
		// Color only on real terminals, honoring NO_COLOR; enableVT switches on
		// ANSI processing in Windows consoles (no-op elsewhere).
		ColorOut: colorSupported(isTTY(os.Stdout), os.Getenv) && enableVT(os.Stdout),
		ColorErr: colorSupported(isTTY(os.Stderr), os.Getenv) && enableVT(os.Stderr),
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code := cli.Execute(ctx, rt, os.Args[1:])
	stop()
	os.Exit(code)
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
