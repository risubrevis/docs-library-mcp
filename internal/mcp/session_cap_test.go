package mcp

// Focused tests for the live-session cap on the HTTP transport (http.go):
// the registry refuses a new handshake when full, replaces TTL-expired
// sessions, and tolerates concurrent create/get/delete without corruption
// (run with -race in CI). The cap only guards completed handshakes: the
// transport creates a session after the initialize handling succeeds, so
// notification- and error-shaped requests consume nothing.

import (
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

// fillRegistry performs maxLiveSessions handshakes at the store level and
// returns the first issued id for later teardown.
func fillRegistry(t *testing.T, store *sessionStore) string {
	t.Helper()
	firstID := ""
	for i := 0; i < maxLiveSessions; i++ {
		entry, err := store.create()
		if err != nil {
			t.Fatalf("create session %d: %v", i, err)
		}
		if i == 0 {
			firstID = entry.id
		}
	}
	return firstID
}

func registrySize(store *sessionStore) int {
	store.mu.Lock()
	defer store.mu.Unlock()
	return len(store.sessions)
}

func TestSessionStoreCapsLiveSessions(t *testing.T) {
	store := newSessionStore()
	firstID := fillRegistry(t, store)

	if size := registrySize(store); size != maxLiveSessions {
		t.Fatalf("registry size = %d, want %d", size, maxLiveSessions)
	}

	entry, err := store.create()
	if entry != nil || !errors.Is(err, errSessionAtCapacity) {
		t.Fatalf("create at capacity = (%v, %v), want (nil, errSessionAtCapacity)", entry, err)
	}

	// Tearing one session down frees a slot for the next handshake.
	if !store.delete(firstID) {
		t.Fatalf("delete of issued session %q must succeed", firstID)
	}
	entry, err = store.create()
	if err != nil {
		t.Fatalf("create after teardown: %v", err)
	}
	if entry.id == firstID {
		t.Errorf("new session id %q must differ from the torn-down id", entry.id)
	}
}

// The cap never starves honest clients: creation at capacity first sweeps
// TTL-expired sessions, so an expired entry is replaced rather than blocking.
func TestSessionStoreReplacesExpiredSessionsWhenFull(t *testing.T) {
	store := newSessionStore()
	firstID := fillRegistry(t, store)

	// Backdate exactly one session past the TTL so the sweep inside create
	// frees precisely its slot.
	store.mu.Lock()
	store.sessions[firstID].lastSeen = time.Now().Add(-2 * sessionTTL)
	store.mu.Unlock()

	entry, err := store.create()
	if err != nil {
		t.Fatalf("create with an expired session swept: %v", err)
	}
	if size := registrySize(store); size != maxLiveSessions {
		t.Fatalf("registry size = %d, want %d after replacing the expired session", size, maxLiveSessions)
	}
	if _, alive := store.get(firstID); alive {
		t.Errorf("expired session %q must have been swept", firstID)
	}
	if entry.id == firstID {
		t.Errorf("replacement session reused the swept id %q", firstID)
	}
}

// The transport wires the store's capacity error to a 429 refusal that keeps
// the session headers contract intact: no id is issued on rejection, and a
// torn-down session makes room for the next successful handshake.
func TestHTTPTransportRejectsInitializeWhenRegistryFull(t *testing.T) {
	transport := newTestTransport(t)
	firstID := fillRegistry(t, transport.sessions)

	overflow := postMCP(t, transport, "", rpcMessage(t, 1, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
	}))
	assertHTTPError(t, overflow, http.StatusTooManyRequests)
	if got := overflow.Header().Get(headerSessionID); got != "" {
		t.Errorf("429 must not issue a %s, got %q", headerSessionID, got)
	}

	// Shapes that never complete a handshake are answered without spending
	// (or even consulting) capacity: no 429 is owed to them, and the
	// registry stays exactly as full as before.
	notification := postMCP(t, transport, "", rpcMessage(t, nil, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
	}))
	if notification.Code != http.StatusAccepted {
		t.Errorf("notification initialize at capacity = %d, want %d", notification.Code, http.StatusAccepted)
	}
	failedInitialize := postMCP(t, transport, "", rpcMessage(t, 2, MethodInitialize, "bogus-params"))
	requireRPCError(t, requireJSONRPCBody(t, failedInitialize, http.StatusOK), codeInvalidParams)
	if size := registrySize(transport.sessions); size != maxLiveSessions {
		t.Errorf("registry size = %d, want %d: failed shapes must not shrink or grow it", size, maxLiveSessions)
	}

	if !transport.sessions.delete(firstID) {
		t.Fatalf("teardown of issued session %q must succeed", firstID)
	}

	recorder := postMCP(t, transport, "", rpcMessage(t, 3, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
	}))
	requireJSONRPCBody(t, recorder, http.StatusOK)
	if got := recorder.Header().Get(headerSessionID); got == "" {
		t.Error("initialize after capacity was freed must issue a session id")
	}
}

// Concurrent handshakes, lookups, and teardowns interleave around the cap
// without corrupting the registry invariant. This test is only meaningful
// under -race.
func TestSessionStoreConcurrentCreateGetDeleteWithinCap(t *testing.T) {
	store := newSessionStore()
	const attempts = 80
	workers := 8

	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < attempts; i++ {
				switch (worker + i) % 3 {
				case 0:
					if entry, err := store.create(); err == nil && i%2 == 0 {
						// Terminate roughly half promptly so create and the
						// delete path interleave across workers.
						store.delete(entry.id)
					}
				case 1:
					if _, ok := store.get("does-not-exist"); ok {
						t.Error("unknown id must not resolve")
					}
				case 2:
					store.delete("does-not-exist")
				}
			}
		}(worker)
	}
	wg.Wait()

	if size := registrySize(store); size > maxLiveSessions {
		t.Fatalf("registry size = %d, want <= %d", size, maxLiveSessions)
	}
}
