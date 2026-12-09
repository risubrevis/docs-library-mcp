package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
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

	// maxLiveSessions bounds the session registry. A session is issued at
	// the END of a successful initialize: the handshake is validated first,
	// and a new handshake reaps TTL-expired sessions before a full registry
	// refuses it instead of letting a flood of failed or notification-shaped
	// initializes orphan slots.
	maxLiveSessions = 256
)

// errSessionAtCapacity reports a registry that is still full after the TTL
// sweep; the HTTP layer maps it onto 429 so clients can retry once existing
// sessions expire or are deleted.
var errSessionAtCapacity = errors.New("session registry is full")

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
		// The only error Handle returns is a response-encoding failure, a
		// server bug whose text is unfit for the wire; there is no log sink
		// here to keep it, so the detail is dropped.
		writeHTTPError(w, http.StatusInternalServerError, "failed to process request")
		return
	}
	if response == nil {
		// Notifications get acknowledgement, not a JSON-RPC reply.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// serveInitialize performs the handshake: the protocol layer runs first, and
// only a confirmed successful, non-notification initialize is rewarded with a
// fresh session echoed in the response header so subsequent requests can
// present it. Nothing spends a slot for a notification (202, one-shot), a
// malformed request, or a rejected handshake — those would otherwise orphan
// registry capacity until the idle TTL, letting a cross-site initialize flood
// starve legitimate clients. A registry still at its cap after the sweep
// answers 429, because refusing the handshake promptly is the protocol-valid
// transport rejection a client can react to.
func (t *HTTPTransport) serveInitialize(w http.ResponseWriter, ctx context.Context, raw []byte) {
	response, err := t.handler.Handle(ctx, raw)
	if err != nil {
		// Same encode-failure-only path as servePOST: never echo the text.
		writeHTTPError(w, http.StatusInternalServerError, "failed to process initialize")
		return
	}
	if response == nil {
		// A notification-shaped initialize never completed a handshake, so
		// the response cannot point a client at a session header either.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if !isHandshakeResponse(response) {
		// The protocol layer rejected the initialize (parse error, invalid
		// request or params): answering the JSON-RPC error without issuing a
		// session is the whole point of handling before creating.
		writeJSON(w, http.StatusOK, response)
		return
	}

	entry, err := t.sessions.create()
	if err != nil {
		if errors.Is(err, errSessionAtCapacity) {
			writeHTTPError(w, http.StatusTooManyRequests,
				"too many live sessions; retry once existing sessions expire or are deleted")
			return
		}
		writeHTTPError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	w.Header().Set(headerSessionID, entry.id)
	writeJSON(w, http.StatusOK, response)
}

// isHandshakeResponse reports whether the encoded bytes are a successful
// initialize result rather than a JSON-RPC error reply; only that shape
// deserves a registry slot. Unmarshal failures cannot occur for bytes this
// same statement just marshaled, so a miss simply keeps the slot unspent.
func isHandshakeResponse(response []byte) bool {
	var envelope rpcResponse
	if err := json.Unmarshal(response, &envelope); err != nil {
		return false
	}
	return envelope.Error == nil && envelope.Result != nil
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
	if len(s.sessions) >= maxLiveSessions {
		return nil, errSessionAtCapacity
	}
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
