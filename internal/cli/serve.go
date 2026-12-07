package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/server"
)

// serverLogFileName is the append-only log file serve keeps under the state
// directory, so request history survives restarts.
const serverLogFileName = "server.log"

// logFilePerm keeps the server log private to the owner, matching the
// restricted mode of the state directory itself.
const logFilePerm = 0o600

// serveOptions carries the resolved runtime settings for one server run.
type serveOptions struct {
	addr     string
	dbPath   string
	stateDir string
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
requests. Settings resolve in this order: --addr/--db flags, then the
DOCS_LIBRARY_MCP_ADDR and DOCS_LIBRARY_MCP_DB environment variables, then
optional config.yaml overrides, then XDG defaults. Request logs are written
to server.log under the XDG state directory.`,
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

	logFile, err := openServerLog(opts.stateDir)
	if err != nil {
		return err
	}
	if logFile != nil {
		defer logFile.Close()
		// server.New captures slog.Default(), so the file sink must be
		// installed before the server is built; afterwards every access and
		// panic record lands in the state directory instead of stderr.
		slog.SetDefault(slog.New(slog.NewTextHandler(logFile, nil)))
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
	if logFile != nil {
		fmt.Fprintf(out, "Server log at %s\n", filepath.Join(opts.stateDir, serverLogFileName))
	}

	// Start blocks until shutdown, so the endpoint lines print first to
	// confirm the configuration the process actually runs with.
	return srv.Start(ctx)
}

// resolveServeOptions applies flags on top of the resolved configuration:
// config.Load() provides the full precedence chain (XDG defaults, config.yaml
// overrides, DOCS_LIBRARY_MCP_* environment variables), and any --addr/--db
// flag set explicitly on the command line overrides its layer.
func resolveServeOptions(cmd *cobra.Command, opts serveOptions) (serveOptions, error) {
	cfg, err := config.Load()
	if err != nil {
		return serveOptions{}, err
	}
	opts.stateDir = cfg.StateDir
	if !cmd.Flags().Changed("addr") {
		opts.addr = cfg.Addr
	}
	if !cmd.Flags().Changed("db") {
		opts.dbPath = cfg.DBPath
	}
	return opts, nil
}

// openServerLog opens the server log under stateDir. An empty stateDir - a
// machine without a resolvable XDG root - returns nil, falling back to
// slog's default stderr sink rather than failing a server that runs fine.
func openServerLog(stateDir string) (*os.File, error) {
	if stateDir == "" {
		return nil, nil
	}
	file, err := os.OpenFile(filepath.Join(stateDir, serverLogFileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFilePerm)
	if err != nil {
		return nil, fmt.Errorf("open server log: %w", err)
	}
	return file, nil
}

// displayAddr renders a host-less address such as ":8765" as a clickable
// loopback URL instead of printing "http://:8765/".
func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "127.0.0.1" + addr
	}
	return addr
}
