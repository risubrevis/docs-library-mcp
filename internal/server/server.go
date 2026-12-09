// Package server multiplexes the embedded SPA, the REST API, and the MCP
// transport on a single port (design D10). It owns routing and middleware;
// handlers live in internal/api and internal/mcp.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

const (
	// shutdownGrace bounds how long in-flight requests, including streaming
	// MCP responses, may drain before the process exits.
	shutdownGrace = 10 * time.Second

	// readHeaderTimeout caps the time to read request headers alone. Read
	// and write deadlines stay unset: streaming responses are legitimate,
	// while unbounded header reads are what slow-loris clients exploit.
	readHeaderTimeout = 10 * time.Second
)

// Server is the single-port HTTP server: the embedded SPA, the REST API, and
// the MCP Streamable HTTP transport share one route table and one middleware
// chain (design D10).
type Server struct {
	addr          string
	db            *storage.DB
	mux           *http.ServeMux
	spa           spaHandler
	hostAllowlist hostAllowlist
	httpd         *http.Server
	logger        *slog.Logger
}

// New builds the server and wires its route table onto the middleware chain:
// the real REST handlers and MCP transport mount over the open database, and
// the SPA plus /api catch-alls surround them.
func New(addr string, db *storage.DB) *Server {
	s := &Server{
		addr:   addr,
		db:     db,
		mux:    http.NewServeMux(),
		logger: slog.Default(),
	}
	s.spa = newEmbeddedSPAHandler()
	s.hostAllowlist = newHostAllowlist(addr)
	s.registerRoutes()

	s.httpd = &http.Server{
		Addr:              addr,
		Handler:           s.buildHandler(),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	return s
}

// buildHandler assembles the middleware chain around the route table. The
// nil-database stub router in the tests reuses it, so its answers keep
// running the production middleware wire.
func (s *Server) buildHandler() http.Handler {
	return loggingMiddleware(s.logger,
		// The security guards run inside recovery, so rejections obey
		// the panic policy and keep access-log lines; the security
		// headers wrap everything, panic responses included.
		securityHeadersMiddleware(recoveryMiddleware(s.logger,
			hostGuardMiddleware(s.hostAllowlist, s.logger,
				apiWriteGuardMiddleware(s.mux)))))
}

// Start binds the address and serves until ctx is canceled or serving fails.
// Cancellation triggers a graceful shutdown, after which Start returns nil.
func (s *Server) Start(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.addr, err)
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- s.httpd.Serve(listener) }()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("http serve: %w", err)
	case <-ctx.Done():
		if err := s.shutdown(); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		return nil
	}
}

// Shutdown stops accepting new requests and drains in-flight ones within the
// shutdown grace. It is safe to call repeatedly and after Start has returned.
func (s *Server) Shutdown() error {
	return s.shutdown()
}

func (s *Server) shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	return s.httpd.Shutdown(ctx)
}
