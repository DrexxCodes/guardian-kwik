package cli

import (
	"flag"
	"log/slog"
	"os"

	"github.com/drexx-technologies/guardian/internal/server"
)

func serverCmd() *Command {
	return &Command{
		Name: "server", Short: "Run and inspect a Guardian server",
		Sub: []*Command{
			{
				Name: "start", Short: "Start the Guardian server in the foreground", Usage: "server start [--addr :8787] [--data DIR]",
				Setup: func(fs *flag.FlagSet) {
					d := server.DefaultConfig()
					fs.String("addr", d.Addr, "listen address")
					fs.String("data", d.DataDir, "data directory")
				},
				Run: func(c *Call) error {
					cfg := server.DefaultConfig()
					cfg.Addr, cfg.DataDir = c.Str("addr"), c.Str("data")
					cfg.Logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
					srv, err := server.New(cfg)
					if err != nil {
						return err
					}
					return srv.Run(c.Ctx)
				},
			},
			{
				Name: "status", Short: "Check the configured server", Usage: "server status",
				Run: func(c *Call) error {
					conn, err := c.RT.App.Anonymous(c.project())
					if err != nil {
						return err
					}
					h, err := conn.Client.Health(c.Ctx)
					if err != nil {
						return err
					}
					if c.Opts.JSON {
						writeJSON(c.RT.Out, map[string]any{"server": conn.URL, "health": h})
						return nil
					}
					c.println("Server: %s\nStatus: %s\nVersion: %s (API %s)", conn.URL, h.Status, h.Version, h.APIVersion)
					return nil
				},
			},
		},
	}
}
