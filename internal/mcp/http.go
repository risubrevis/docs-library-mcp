package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// The Streamable HTTP profile (design D8): one JSON-RPC message per POST,
// JSON responses instead of SSE streams, DELETE for session teardown, and
// 405 for the standing-stream methods the server does not offer.
const (
	acceptJSON        = "application/json"
	acceptEventStream = "text/event-stream"

	headerSessionID       = "Mcp-Session-Id"
	headerProtocolVersion = "Mcp-Protocol-Version"
	headerAllow           = "Allow"
	allowedMCPMethods     = "POST, DELETE"

	// sessionTTL bounds how long a session may idle before the lazy sweep
	// drops it; every recognized request refreshes the window.
	sessionTTL = 30 * time.Minute

	// sessionIDBytes yields 64 hex characters, long enough to resist guessing.
	sessionIDBytes = 32

	// maxRequestBytes caps one JSON-RPC request so a runaway client cannot
	// exhaust memory on a machine meant to run quietly.
	maxRequestBytes = 1 << 20
)

// HTTPTransport adapts the transport-agnostic Handler to the Streamable HTTP
// profile: sessions are issued at initialize, gate every later exchange, and
// die at DELETE or after the idle TTL.
type HTTPTransport struct {
	handler  *Handler
	sessions *sessionStore
}

// NewHTTPTransport builds the transport over the shared protocol handler,
// owning the session lifecycle end to end.
func NewHTTPTransport(db *storage.DB) *HTTPTransport {
	return &HTTPTransport{
		handler:  NewHandler(db),
		sessions: newSessionStore(),
	}
}

// ServeHTTP answers the Streamable HTTP verbs: POST exchanges JSON-RPC
// messages, DELETE terminates a session, everything else is refused with the
// allowed set.
func (t *HTTPTransport) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		t.servePOST(w, r)
	case http.MethodDelete:
		t.serveDELETE(w, r)
	default:
		t.writeMethodNotAllowed(w)
	}
}

func (t *HTTPTransport) servePOST(w http.ResponseWriter, r *http.Request) {
	if !acceptsJSONAndEventStream(r.Header.Values("Accept")) {
		writeHTTPError(w, http.StatusNotAcceptable,
			"Accept header must include both "+acceptJSON+" and "+acceptEventStream)
		return
	}

	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		writeHTTPError(w, http.StatusRequestEntityTooLarge, "request body exceeds the size limit")
		return
	}

	envelope := peekEnvelope(raw)
	if envelope.Method == MethodInitialize {
		t.serveInitialize(w, r.Context(), raw)
		return
	}

	if !t.validateSession(w, r) {
		return
	}

	response, err := t.handler.Handle(r.Context(), raw)
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "process request: "+err.Error())
		return
	}
	if response == nil {
		// Notifications get acknowledgement, not a JSON-RPC reply.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// serveInitialize performs the handshake: a fresh session is issued and
// echoed in the response header so subsequent requests can present it.
func (t *HTTPTransport) serveInitialize(w http.ResponseWriter, ctx context.Context, raw []byte) {
	entry, err := t.sessions.create()
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "create session: "+err.Error())
		return
	}

	response, err := t.handler.Handle(ctx, raw)
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "process initialize: "+err.Error())
		return
	}
	if response == nil {
		// A notification-shaped initialize never completed a handshake, so
		// the response cannot point a client at a session header either.
		w.WriteHeader(http.StatusAccepted)
		return
	}

	w.Header().Set(headerSessionID, entry.id)
	writeJSON(w, http.StatusOK, response)
}

func (t *HTTPTransport) serveDELETE(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get(headerSessionID)
	if id == "" {
		writeHTTPError(w, http.StatusBadRequest, "missing "+headerSessionID+" header; nothing to terminate")
		return
	}
	if !t.sessions.delete(id) {
		writeHTTPError(w, http.StatusNotFound, "unknown or expired session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// validateSession enforces the non-initialize contract: the header must be
// present, the session must still be live, and an explicit protocol version
// must match the only revision this server speaks.
func (t *HTTPTransport) validateSession(w http.ResponseWriter, r *http.Request) bool {
	id := r.Header.Get(headerSessionID)
	if id == "" {
		writeHTTPError(w, http.StatusBadRequest,
			"missing "+headerSessionID+" header; POST initialize first")
		return false
	}
	if _, ok := t.sessions.get(id); !ok {
		writeHTTPError(w, http.StatusNotFound, "unknown or expired session; POST initialize again")
		return false
	}
	if version := r.Header.Get(headerProtocolVersion); version != "" && version != ProtocolVersion {
		writeHTTPError(w, http.StatusBadRequest, fmt.Sprintf(
			"unsupported %s %q; this server speaks %s", headerProtocolVersion, version, ProtocolVersion))
		return false
	}
	return true
}

func (t *HTTPTransport) writeMethodNotAllowed(w http.ResponseWriter) {
	w.Header().Set(headerAllow, allowedMCPMethods)
	writeHTTPError(w, http.StatusMethodNotAllowed, "method not allowed")
}

// peekEnvelope pulls just the method out of the message to route the
// transport. A malformed body peeks as an empty request and still flows to
// Handle, which owns every JSON-RPC-level error mapping.
func peekEnvelope(raw []byte) rpcRequest {
	var envelope rpcRequest
	_ = json.Unmarshal(raw, &envelope)
	return envelope
}

// acceptsJSONAndEventStream verifies the client explicitly offered both
// response media types, as the Streamable HTTP profile requires on every
// POST; type wildcards do not count as an offer.
func acceptsJSONAndEventStream(acceptValues []string) bool {
	jsonOffered := false
	streamOffered := false
	for _, value := range acceptValues {
		for _, part := range strings.Split(value, ",") {
			mediaType := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
			switch {
			case strings.EqualFold(mediaType, acceptJSON):
				jsonOffered = true
			case strings.EqualFold(mediaType, acceptEventStream):
				streamOffered = true
			}
		}
	}
	return jsonOffered && streamOffered
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", acceptJSON)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeHTTPError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", acceptJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// sessionStore tracks live MCP sessions in memory: issued at initialize,
// refreshed on use, removed at DELETE, and swept lazily after the idle TTL.
type sessionStore struct {
	mu       sync.Mutex
	sessions map[string]*session
}

type session struct {
	id        string
	createdAt time.Time
	lastSeen  time.Time
}

func newSessionStore() *sessionStore {
	return &sessionStore{sessions: make(map[string]*session)}
}

func (s *sessionStore) create() (*session, error) {
	id, err := newSessionID()
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.sweep(now)
	entry := &session{id: id, createdAt: now, lastSeen: now}
	s.sessions[id] = entry
	return entry, nil
}

// get returns the live session with the given id and refreshes its idle
// window. Expiry is enforced here (and at create) so no background worker is
// needed.
func (s *sessionStore) get(id string) (*session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.sweep(now)
	entry, ok := s.sessions[id]
	if ok {
		entry.lastSeen = now
	}
	return entry, ok
}

// delete removes the session and reports whether it existed, letting callers
// separate genuine termination from a replayed delete.
func (s *sessionStore) delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.sessions[id]
	delete(s.sessions, id)
	return ok
}

func (s *sessionStore) sweep(now time.Time) {
	for id, entry := range s.sessions {
		if now.Sub(entry.lastSeen) > sessionTTL {
			delete(s.sessions, id)
		}
	}
}

// newSessionID draws 32 CSPRNG bytes and hex-encodes them into a 64-character
// id with no guessable structure; crypto/rand, never math/rand.
func newSessionID() (string, error) {
	id := make([]byte, sessionIDBytes)
	if _, err := rand.Read(id); err != nil {
		return "", fmt.Errorf("generate session id: %w", err)
	}
	return hex.EncodeToString(id), nil
}
