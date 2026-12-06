package core

import (
	"errors"
	"fmt"
)

// Error types that MCP, REST, and CLI adapters map to their respective
// error conventions (JSON-RPC codes, HTTP status codes, CLI exit codes)
// without leaking business logic into the transport layers.

type ErrorKind int

const (
	KindNotFound ErrorKind = iota
	KindValidation
	KindConflict
	KindStorage
)

// Error is a typed domain error carrying enough context for transport
// adapters to produce meaningful responses.
type Error struct {
	Kind     ErrorKind
	Resource string // "library", "section", "library+sections"
	ID       string // the identifier involved, if any
	Reason   string // human-readable explanation
	Cause    error  // wrapped underlying error, if any
}

func (e *Error) Error() string {
	if e.ID != "" {
		return fmt.Sprintf("%s %s: %s", e.Resource, e.ID, e.Reason)
	}
	return fmt.Sprintf("%s: %s", e.Resource, e.Reason)
}

func (e *Error) Unwrap() error { return e.Cause }

func NewNotFoundError(resource, id, reason string) *Error {
	return &Error{Kind: KindNotFound, Resource: resource, ID: id, Reason: reason}
}

func NewValidationError(resource, id, reason string) *Error {
	return &Error{Kind: KindValidation, Resource: resource, ID: id, Reason: reason}
}

func NewConflictError(resource, id, reason string) *Error {
	return &Error{Kind: KindConflict, Resource: resource, ID: id, Reason: reason}
}

func NewStorageError(resource, reason string, cause error) *Error {
	return &Error{Kind: KindStorage, Resource: resource, Reason: reason, Cause: cause}
}

// AsError returns a typed *Error if err wraps one, or nil.
func AsError(err error) *Error {
	var domainErr *Error
	if errors.As(err, &domainErr) {
		return domainErr
	}
	return nil
}

// IsNotFound reports whether err is a KindNotFound domain error.
func IsNotFound(err error) bool {
	var domainErr *Error
	return errors.As(err, &domainErr) && domainErr.Kind == KindNotFound
}

// IsValidation reports whether err is a KindValidation domain error.
func IsValidation(err error) bool {
	var domainErr *Error
	return errors.As(err, &domainErr) && domainErr.Kind == KindValidation
}

// IsConflict reports whether err is a KindConflict domain error.
func IsConflict(err error) bool {
	var domainErr *Error
	return errors.As(err, &domainErr) && domainErr.Kind == KindConflict
}
