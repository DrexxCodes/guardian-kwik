// Command kwik is a local dependency manager.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/drexx-technologies/kwik/internal/cli"
	"github.com/drexx-technologies/kwik/internal/config"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.2.0"

func main() {
	home, _ := os.UserHomeDir()
	cfg, err := config.Load(os.Getenv, home)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fi, _ := os.Stderr.Stat()
	rt := &cli.Runtime{
		Out: os.Stdout, Err: os.Stderr, In: os.Stdin, Cfg: cfg, Cwd: cwd, Version: version,
		IsTTY: fi != nil && fi.Mode()&os.ModeCharDevice != 0,
	}
	os.Exit(cli.Execute(ctx, rt, os.Args[1:]))
}
