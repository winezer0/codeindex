package contract

import (
	"context"
	"errors"
	"fmt"
)

var (
	// ErrNilStore indicates that a query service has no graph store.
	ErrNilStore = errors.New("nil graph store")
	// ErrEmptyQuery indicates that a required query argument is empty.
	ErrEmptyQuery = errors.New("empty query")
	// ErrNodeNotFound indicates that a query target could not be resolved.
	ErrNodeNotFound = errors.New("node not found")
	// ErrSearchRootRequired indicates that raw text search has no configured repository root.
	ErrSearchRootRequired = errors.New("search root required")
	// ErrCapabilityUnavailable indicates that an optional backend capability is not available.
	ErrCapabilityUnavailable = errors.New("capability unavailable")
	// ErrBackendUnavailable indicates that the graph backend cannot serve the operation.
	ErrBackendUnavailable = errors.New("backend unavailable")
)

// BackendError preserves the failed backend operation while exposing a stable transport code.
type BackendError struct {
	Op  string
	Err error
}

func (e *BackendError) Error() string {
	if e == nil {
		return ErrBackendUnavailable.Error()
	}
	if e.Op == "" {
		return fmt.Sprintf("%s: %v", ErrBackendUnavailable, e.Err)
	}
	return fmt.Sprintf("%s: %s: %v", ErrBackendUnavailable, e.Op, e.Err)
}

func (e *BackendError) Unwrap() error {
	if e == nil {
		return ErrBackendUnavailable
	}
	return errors.Join(ErrBackendUnavailable, e.Err)
}

// WrapBackendError marks a backend failure without losing its original cause.
func WrapBackendError(op string, err error) error {
	if err == nil {
		return nil
	}
	return &BackendError{Op: op, Err: err}
}

// ErrorCode returns the stable transport-neutral code for a contract error.
// Unknown non-nil errors are classified as internal_error.
func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, ErrCapabilityUnavailable):
		return "capability_unavailable"
	case errors.Is(err, ErrBackendUnavailable):
		return "backend_unavailable"
	case errors.Is(err, ErrNilStore):
		return "nil_store"
	case errors.Is(err, ErrEmptyQuery):
		return "empty_query"
	case errors.Is(err, ErrNodeNotFound):
		return "node_not_found"
	case errors.Is(err, ErrSearchRootRequired):
		return "search_root_required"
	default:
		return "internal_error"
	}
}
