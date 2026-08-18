package graph_store

import (
	"errors"
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// ErrBackendUnavailable identifies a graph backend that cannot serve an operation.
var ErrBackendUnavailable = errors.New("backend unavailable")

// ErrProjectionEdgePersistence identifies an attempted query projection write.
var ErrProjectionEdgePersistence = errors.New("query projection edge cannot be persisted")

// ValidatePersistedEdges rejects query-only edges at graph mutation boundaries.
func ValidatePersistedEdges(edges []*basetypes.Edge) error {
	for _, edge := range edges {
		if edge != nil && basetypes.IsProjectionEdge(edge.Kind) {
			return fmt.Errorf("%w: %s", ErrProjectionEdgePersistence, edge.Kind)
		}
	}
	return nil
}

// BackendError preserves the backend operation and original cause.
type BackendError struct {
	Backend string
	Op      string
	Err     error
}

func (e *BackendError) Error() string {
	if e == nil {
		return ErrBackendUnavailable.Error()
	}
	if e.Backend == "" && e.Op == "" {
		return fmt.Sprintf("%s: %v", ErrBackendUnavailable, e.Err)
	}
	if e.Backend == "" {
		return fmt.Sprintf("%s: %s: %v", ErrBackendUnavailable, e.Op, e.Err)
	}
	if e.Op == "" {
		return fmt.Sprintf("%s: %s: %v", ErrBackendUnavailable, e.Backend, e.Err)
	}
	return fmt.Sprintf("%s: %s/%s: %v", ErrBackendUnavailable, e.Backend, e.Op, e.Err)
}

func (e *BackendError) Unwrap() error {
	if e == nil {
		return ErrBackendUnavailable
	}
	return errors.Join(ErrBackendUnavailable, e.Err)
}

// WrapBackendError classifies a backend failure without losing its cause.
func WrapBackendError(backend, op string, err error) error {
	if err == nil {
		return nil
	}
	return &BackendError{Backend: backend, Op: op, Err: err}
}
