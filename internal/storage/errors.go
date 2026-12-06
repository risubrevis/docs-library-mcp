package storage

import (
	"errors"
	"fmt"
)

// ErrNotFound marks lookups that failed because the record does not exist.
// Use IsNotFound to classify it without matching error strings.
var ErrNotFound = errors.New("record not found")

func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound)
}

func notFound(resource string, id any) error {
	return fmt.Errorf("%w: %s %q", ErrNotFound, resource, id)
}
