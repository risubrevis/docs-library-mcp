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

	// ServerName and ServerVersion fill the initialize handshake's serverInfo.
	ServerName    = "docs-library-mcp"
	ServerVersion = "dev"
)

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
}

// NewHandler wires the protocol layer to the core services built on db.
func NewHandler(db *storage.DB) *Handler {
	return &Handler{
		libraries: core.NewLibraryService(db),
		search:    core.NewSearchService(db),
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
		ServerInfo:      serverInfo{Name: ServerName, Version: ServerVersion},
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
// broken on our side is internal error (-32603).
func errorFromDomain(err error) *rpcError {
	if err == nil {
		return nil
	}
	domainErr := core.AsError(err)
	if domainErr == nil {
		return &rpcError{Code: codeInternalError, Message: "internal error: " + err.Error()}
	}
	switch domainErr.Kind {
	case core.KindNotFound:
		return notFoundToRPCError(domainErr)
	case core.KindValidation:
		return invalidParams(domainErr.Error())
	default:
		// KindConflict and KindStorage carry no caller-fixable guidance, and
		// future kinds fail closed to internal error.
		return &rpcError{Code: codeInternalError, Message: "internal error: " + domainErr.Error()}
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
