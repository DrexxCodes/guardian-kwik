// Command guardian-server runs the Guardian server.
//
// Usage:
//
//	guardian-server [--addr :8787] [--data ./guardian-data]
//	guardian-server admin create <username>   (password from GUARDIAN_ADMIN_PASSWORD or stdin)
//	guardian-server user create <username>    (a contributor account; password from GUARDIAN_USER_PASSWORD or stdin)
//	guardian-server --version
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/drexx-technologies/guardian/internal/server"
	"github.com/drexx-technologies/guardian/internal/version"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	cfg := server.DefaultConfig()
	if v := os.Getenv("GUARDIAN_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("GUARDIAN_DATA"); v != "" {
		cfg.DataDir = v
	}
	var showVersion bool
	var logLevel string
	fs := flag.NewFlagSet("guardian-server", flag.ContinueOnError)
	fs.StringVar(&cfg.Addr, "addr", cfg.Addr, "listen address (env GUARDIAN_ADDR)")
	fs.StringVar(&cfg.DataDir, "data", cfg.DataDir, "data directory (env GUARDIAN_DATA)")
	fs.Int64Var(&cfg.MaxUploadBytes, "max-upload-bytes", cfg.MaxUploadBytes, "maximum size of one upload")
	fs.StringVar(&logLevel, "log-level", envOr("GUARDIAN_LOG_LEVEL", "info"), "debug, info, warn or error")
	fs.BoolVar(&showVersion, "version", false, "print version")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if showVersion {
		fmt.Println("guardian-server", version.Version)
		return 0
	}
	cfg.Logger = newLogger(logLevel)

	srv, err := server.New(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	rest := fs.Args()
	if len(rest) >= 2 && rest[0] == "admin" && rest[1] == "create" {
		return createAccount(srv, rest[2:], true)
	}
	if len(rest) >= 2 && rest[0] == "user" && rest[1] == "create" {
		return createAccount(srv, rest[2:], false)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if n, _ := srv.Auth().UserCount(ctx); n == 0 {
		cfg.Logger.Warn("no users exist; create an admin with: guardian-server admin create <username>, then teammates with: guardian-server user create <username>")
	}
	if err := srv.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

// createAccount makes an admin (server operator: acts as creator on every
// project) or a regular user (a contributor on every project except the ones
// they create themselves).
func createAccount(srv *server.Server, args []string, admin bool) int {
	kind, env := "user", "GUARDIAN_USER_PASSWORD"
	if admin {
		kind, env = "admin", "GUARDIAN_ADMIN_PASSWORD"
	}
	if len(args) != 1 {
		fmt.Fprintf(os.Stderr, "usage: guardian-server %s create <username>\n", kind)
		return 2
	}
	password := os.Getenv(env)
	if password == "" {
		fmt.Fprint(os.Stderr, "Password (min 8 characters): ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		password = strings.TrimRight(line, "\r\n")
	}
	u, err := srv.Auth().CreateUser(context.Background(), args[0], password, admin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Printf("Created %s %q\n", kind, u.Username)
	return 0
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
