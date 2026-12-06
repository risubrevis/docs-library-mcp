package mcp

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

const (
	// maxRequestLineSize bounds one JSON-RPC line. Tool arguments stay small,
	// but a request may quote large markdown, so the ceiling sits far above
	// any real conversation while still capping a runaway input stream.
	maxRequestLineSize = 1 << 20

	// scannerStartBuffer covers a typical batch of request lines without
	// regrowing bufio's intermediate buffer.
	scannerStartBuffer = 8 * 1024
)

// StdioTransport serves the MCP protocol over stdin and stdout, one JSON-RPC
// request per input line and one response per output line. It carries no
// protocol logic of its own: every line is handed raw to Handler.Handle
// (design D8), so tool behavior is identical to the HTTP transport. stdout
// carries responses only; diagnostics belong on stderr.
type StdioTransport struct {
	handler     *Handler
	scanner     *bufio.Scanner
	output      io.Writer
	diagnostics io.Writer
}

// NewStdioTransport builds the transport for a terminal or pipe session.
func NewStdioTransport(db *storage.DB) *StdioTransport {
	return newStdioTransport(NewHandler(db), os.Stdin, os.Stdout, os.Stderr)
}

// newStdioTransport lets tests inject byte streams in place of the process
// descriptors; the caller keeps ownership of closing every stream.
func newStdioTransport(handler *Handler, input io.Reader, output, diagnostics io.Writer) *StdioTransport {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 0, scannerStartBuffer), maxRequestLineSize)
	return &StdioTransport{
		handler:     handler,
		scanner:     scanner,
		output:      output,
		diagnostics: diagnostics,
	}
}

// Run serves requests until stdin reaches EOF, a stream fails, or ctx is
// cancelled; the first two and a cancellation all end gracefully with nil.
// A blocked Scan cannot be woken by the context, so the loop runs on its own
// goroutine and Run returns as soon as cancellation wins the select. The
// parked reader still ends with the session's EOF and exits silently.
func (t *StdioTransport) Run(ctx context.Context) error {
	served := make(chan error, 1)
	go func() { served <- t.serveLines(ctx) }()

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
		return nil
	}
}

func (t *StdioTransport) serveLines(ctx context.Context) error {
	for t.scanner.Scan() {
		if err := t.serveLine(ctx, t.scanner.Bytes()); err != nil {
			return err
		}
	}
	if err := t.scanner.Err(); err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	return nil
}

// serveLine processes one request. Cancellation is checked immediately before
// handling and again before writing, so a cancelled Run can serve nothing
// further; at worst an already-completed response drains. A response that
// fails to encode is a server bug and degrades to a diagnostic instead of
// killing an otherwise healthy session, while an unwritable stdout ends the
// session — the client can no longer receive anything.
func (t *StdioTransport) serveLine(ctx context.Context, line []byte) error {
	if ctx.Err() != nil {
		return nil
	}
	response, err := t.handler.Handle(ctx, line)
	if err != nil {
		fmt.Fprintf(t.diagnostics, "stdio transport: dropped response, encoding failed: %v\n", err)
		return nil
	}
	if response == nil || ctx.Err() != nil {
		return nil
	}
	// json.Marshal never emits a raw newline, so appending the delimiter in a
	// single Write keeps each response exactly one self-contained line.
	if _, err := t.output.Write(append(response, '\n')); err != nil {
		return fmt.Errorf("write response to stdout: %w", err)
	}
	return nil
}
