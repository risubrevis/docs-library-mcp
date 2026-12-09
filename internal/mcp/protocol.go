// Package mcp is the transport-agnostic MCP protocol layer: JSON-RPC 2.0
// framing, the initialize handshake, tools/list, and tools/call dispatch into
// the core services (design D1). HTTP and stdio transports feed raw request
// bytes to Handler.Handle and forward whatever it returns, so the protocol
// surface stays byte-identical across transports (design D8).
package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

const (
	// ProtocolVersion is the only MCP revision this server supports, so
	// "negotiation" is: echo a matching request, otherwise answer with this
	// version, which clients treat as the server's latest.
	ProtocolVersion = "2025-06-18"

	// ServerName fills the initialize handshake's serverInfo. The version half
	// comes from the stamped build metadata, threaded into the package by
	// SetServerVersion; serverVersion holds that value.
	ServerName = "docs-library-mcp"
)

// serverVersion is reported in serverInfo. cmd/docs-library-mcp sets it from
// the ldflags-injected build metadata before the CLI (and with it every
// transport) starts; an unstamped build keeps the "dev" default. Handlers
// capture the value at construction, so it must be set before any transport
// is built.
var serverVersion = "dev"

// SetServerVersion threads the stamped build version (main's -X
// main.version value) into the initialize handshake's serverInfo. An empty
// string is ignored, so a binary built without metadata keeps reporting
// "dev". Wiring note: the version only exists as a main-package ldflags
// value; threading it through internal/cli/internal/server constructors
// would touch packages owned elsewhere, so main applies it here instead and
// every constructor-built handler captures it.
func SetServerVersion(version string) {
	if version == "" {
		return
	}
	serverVersion = version
}

// Method names this server answers. The initialized notification is accepted
// and dropped so clients can complete the MCP handshake.
const (
	MethodInitialize  = "initialize"
	MethodInitialized = "notifications/initialized"
	MethodToolsList   = "tools/list"
	MethodToolsCall   = "tools/call"
)

// JSON-RPC 2.0 error codes.
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

const jsonRPCVersion = "2.0"

// Handler answers MCP requests from the shared database-backed core. No HTTP,
// no stdio, no headers live here: Handle consumes one JSON-RPC message and
// emits the matching response bytes (design D1).
type Handler struct {
	libraries *core.LibraryService
	search    *core.SearchService
	version   string // captured from serverVersion at construction
}

// NewHandler wires the protocol layer to the core services built on db and
// captures the current serverInfo build version.
func NewHandler(db *storage.DB) *Handler {
	return newHandler(db, serverVersion)
}

// newHandler pins the reported version at construction so a handler answers
// consistently for its whole lifetime.
func newHandler(db *storage.DB, version string) *Handler {
	return &Handler{
		libraries: core.NewLibraryService(db),
		search:    core.NewSearchService(db),
		version:   version,
	}
}

// rpcRequest is the inbound JSON-RPC 2.0 envelope. ID stays raw so a missing
// id (notification) remains distinguishable from an explicit null id.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// rpcResponse is the outbound envelope; result and error are mutually
// exclusive per JSON-RPC 2.0.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError is a JSON-RPC error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Handle processes a single JSON-RPC request and returns the encoded
// response, or nil for notifications. Every failure — including unparseable
// input — is encoded as a JSON-RPC error response instead of an error value,
// leaving transports no protocol mapping of their own.
func (h *Handler) Handle(ctx context.Context, raw []byte) ([]byte, error) {
	var request rpcRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		return encodeResponse(errorResponse(nil, codeParseError, "parse error: "+err.Error()))
	}
	if request.JSONRPC != jsonRPCVersion || request.Method == "" {
		return encodeResponse(errorResponse(request.ID, codeInvalidRequest,
			"invalid request: jsonrpc must be \"2.0\" and method must be a non-empty string"))
	}
	if request.ID == nil {
		// Notifications receive no reply; unknown ones are dropped silently.
		return nil, nil
	}

	result, rpcErr := h.dispatch(ctx, request)
	response := &rpcResponse{JSONRPC: jsonRPCVersion, ID: request.ID, Result: result, Error: rpcErr}
	return encodeResponse(response)
}

func (h *Handler) dispatch(ctx context.Context, request rpcRequest) (any, *rpcError) {
	switch request.Method {
	case MethodInitialize:
		return h.handleInitialize(request.Params)
	case MethodToolsList:
		return h.handleToolsList()
	case MethodToolsCall:
		return h.handleToolsCall(ctx, request.Params)
	default:
		return nil, &rpcError{
			Code:    codeMethodNotFound,
			Message: fmt.Sprintf("method not found: %q", request.Method),
		}
	}
}

type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

type initializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    serverCapabilities `json:"capabilities"`
	ServerInfo      serverInfo         `json:"serverInfo"`
}

type serverCapabilities struct {
	Tools *toolsCapability `json:"tools"`
}

type toolsCapability struct{}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (h *Handler) handleInitialize(params json.RawMessage) (any, *rpcError) {
	var requested initializeParams
	if len(params) > 0 {
		if err := json.Unmarshal(params, &requested); err != nil {
			return nil, invalidParams(fmt.Sprintf("decode initialize params: %v", err))
		}
	}
	return initializeResult{
		ProtocolVersion: agreedProtocolVersion(requested.ProtocolVersion),
		Capabilities:    serverCapabilities{Tools: &toolsCapability{}},
		ServerInfo:      serverInfo{Name: ServerName, Version: h.version},
	}, nil
}

// agreedProtocolVersion implements MCP version negotiation with a single
// supported revision: matching requests echo the client's version, everything
// else falls back to the server's latest.
func agreedProtocolVersion(requested string) string {
	if requested == ProtocolVersion {
		return requested
	}
	return ProtocolVersion
}

type toolsListResult struct {
	Tools []toolDefinition `json:"tools"`
}

type toolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

func (h *Handler) handleToolsList() (any, *rpcError) {
	return toolsListResult{Tools: toolDefinitions()}, nil
}

type toolsCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolsCallResult struct {
	Content []contentBlock `json:"content"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (h *Handler) handleToolsCall(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var call toolsCallParams
	if len(params) > 0 {
		if err := json.Unmarshal(params, &call); err != nil {
			return nil, invalidParams(fmt.Sprintf("decode tools/call params: %v", err))
		}
	}
	if call.Name == "" {
		return nil, invalidParams("tools/call requires params.name")
	}

	text, err := h.invokeTool(ctx, call.Name, call.Arguments)
	if err != nil {
		return nil, errorFromDomain(err)
	}
	return toolsCallResult{Content: []contentBlock{{Type: "text", Text: text}}}, nil
}

// errorFromDomain maps the shared core error taxonomy (D1) onto JSON-RPC
// codes: anything the caller typed wrong is invalid params (-32602), anything
// broken on our side is internal error (-32603). Validation, not-found, and
// conflict errors describe caller-visible state and keep their specific
// messages; storage (and any future kind) can embed SQLite/OS driver text in
// its reason, so it responds generically and no driver detail reaches the
// wire. The transports have no log sink of their own, which means internal
// detail is dropped rather than logged — a conscious residual trade.
func errorFromDomain(err error) *rpcError {
	if err == nil {
		return nil
	}
	domainErr := core.AsError(err)
	if domainErr == nil {
		return &rpcError{Code: codeInternalError, Message: "internal error"}
	}
	switch domainErr.Kind {
	case core.KindNotFound:
		return notFoundToRPCError(domainErr)
	case core.KindValidation:
		return invalidParams(domainErr.Error())
	case core.KindConflict:
		return &rpcError{Code: codeInternalError, Message: "internal error: " + domainErr.Error()}
	default:
		return &rpcError{Code: codeInternalError, Message: "internal error: storage operation failed"}
	}
}

// notFoundToRPCError specializes library misses into actionable guidance;
// MCP clients have exactly one discovery tool to point at.
func notFoundToRPCError(err *core.Error) *rpcError {
	if err.Resource == "library" {
		return invalidParams(fmt.Sprintf(
			"library '%s' not found or inactive. Call search_libraries to see available libraries.",
			err.ID))
	}
	return invalidParams(err.Error())
}

func invalidParams(message string) *rpcError {
	return &rpcError{Code: codeInvalidParams, Message: message}
}

func errorResponse(id json.RawMessage, code int, message string) *rpcResponse {
	return &rpcResponse{JSONRPC: jsonRPCVersion, ID: id, Error: &rpcError{Code: code, Message: message}}
}

func encodeResponse(response *rpcResponse) ([]byte, error) {
	return json.Marshal(response)
}
