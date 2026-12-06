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

// Server is the single-port HTTP server. Later milestones register real API
// and MCP handlers in place of today's placeholders.
type Server struct {
	addr   string
	db     *storage.DB
	mux    *http.ServeMux
	spa    spaHandler
	httpd  *http.Server
	logger *slog.Logger
}

// New builds the server and its route table. The database may be nil while
// only placeholder handlers are registered; tasks 4.4-4.6 wire it into the
// real API handlers.
func New(addr string, db *storage.DB) *Server {
	s := &Server{
		addr:   addr,
		db:     db,
		mux:    http.NewServeMux(),
		logger: slog.Default(),
	}
	s.spa = newEmbeddedSPAHandler()
	s.registerRoutes()

	s.httpd = &http.Server{
		Addr: addr,
		// Recovery sits inside logging so panics still produce a complete
		// access-log line carrying the real 500 status.
		Handler:           loggingMiddleware(s.logger, recoveryMiddleware(s.logger, s.mux)),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	return s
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
