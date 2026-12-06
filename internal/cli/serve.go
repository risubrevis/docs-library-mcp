package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/server"
)

// serveOptions carries the resolved runtime settings for one server run.
type serveOptions struct {
	addr   string
	dbPath string
}

func newServeCmd() *cobra.Command {
	opts := serveOptions{}
	cfg := config.Default()
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the local MCP server over Streamable HTTP",
		Long: `Starts the local documentation server on a single port, fully offline.

One process, one port (design D10):
  /       embedded web reader (SPA with history-mode fallback)
  /api/*  REST endpoints for the web reader
  /mcp    MCP Streamable HTTP transport

The listener binds to the loopback interface by default and exposes no
authentication, so a non-loopback --addr puts an unauthenticated server on
the wire. SIGINT/SIGTERM trigger a graceful shutdown that drains in-flight
requests. Settings resolve in this order: --addr/--db flags, then optional
config.yaml overrides, then XDG defaults.`,
		Example: `docs-library-mcp serve
  docs-library-mcp serve --addr 127.0.0.1:8765 --db ~/.local/share/docs-library-mcp/docs.db`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServe(cmd, opts)
		},
	}
	cmd.Flags().StringVar(&opts.addr, "addr", cfg.Addr, "listen address for the MCP server and web reader")
	cmd.Flags().StringVar(&opts.dbPath, "db", cfg.DBPath, "SQLite database file (created if missing)")
	return cmd
}

func runServe(cmd *cobra.Command, opts serveOptions) error {
	opts, err := resolveServeOptions(cmd, opts)
	if err != nil {
		return err
	}

	db, err := openDatabase(opts.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	srv := server.New(opts.addr, db)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "docs-library-mcp serving on %s\n", displayAddr(opts.addr))
	fmt.Fprintf(out, "Web UI at http://%s/\n", displayAddr(opts.addr))

	// Start blocks until shutdown, so the endpoint lines print first to
	// confirm the configuration the process actually runs with.
	return srv.Start(ctx)
}

// resolveServeOptions prefers flags set explicitly and falls back to the
// resolved configuration (XDG defaults plus optional config.yaml overrides)
// for everything else.
func resolveServeOptions(cmd *cobra.Command, opts serveOptions) (serveOptions, error) {
	if cmd.Flags().Changed("addr") && cmd.Flags().Changed("db") {
		return opts, nil
	}
	cfg, err := config.Load()
	if err != nil {
		return serveOptions{}, err
	}
	if !cmd.Flags().Changed("addr") {
		opts.addr = cfg.Addr
	}
	if !cmd.Flags().Changed("db") {
		opts.dbPath = cfg.DBPath
	}
	return opts, nil
}

// displayAddr renders a host-less address such as ":8765" as a clickable
// loopback URL instead of printing "http://:8765/".
func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "127.0.0.1" + addr
	}
	return addr
}
