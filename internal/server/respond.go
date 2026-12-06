package server

import (
	"encoding/json"
	"net/http"
)

// errorBody is the single JSON error shape shared by every HTTP handler.
type errorBody struct {
	Error string `json:"error"`
}

// writeJSONError commits one JSON error response. A failed encode is not
// recoverable: the status line is already on the wire, so the body is
// simply truncated.
func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorBody{Error: message})
}
