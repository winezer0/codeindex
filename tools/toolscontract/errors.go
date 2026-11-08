package toolscontract

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
)

var (
	// ErrNilStore indicates that a query service has no graph store.
	ErrNilStore = errors.New("nil graph store")
	// ErrEmptyQuery indicates that a required query argument is empty.
	ErrEmptyQuery = errors.New("empty query")
	// ErrNodeNotFound indicates that a query target could not be resolved.
	ErrNodeNotFound = errors.New("node not found")
	// ErrAmbiguousScope indicates that a path matches more than one code scope.
	ErrAmbiguousScope = errors.New("ambiguous code scope")
	// ErrSearchRootRequired indicates that raw text search has no configured repository root.
	ErrSearchRootRequired = errors.New("search root required")
	// ErrCapabilityUnavailable indicates that an optional backend capability is not available.
	ErrCapabilityUnavailable = errors.New("capability unavailable")
	// ErrInvalidHotspotNodeKind indicates that a hotspot filter targets a non-callable node kind.
	ErrInvalidHotspotNodeKind = errors.New("invalid hotspot node kind")
	// ErrInvalidHotspotSort indicates an unsupported hotspot sort key or direction.
	ErrInvalidHotspotSort = errors.New("invalid hotspot sort")
	// ErrRevisionMismatch indicates that a continuation or request targets a stale analysis snapshot.
	ErrRevisionMismatch = errors.New("revision mismatch")
	// ErrInvalidFlowQuery indicates an unsupported flow direction, profile, or discovery budget.
	ErrInvalidFlowQuery = errors.New("invalid flow query")
	// ErrInvalidCatalogQuery indicates an unsupported structured graph filter.
	ErrInvalidCatalogQuery = errors.New("invalid catalog query")
	// ErrBackendUnavailable indicates that the graph backend cannot serve the operation.
	ErrBackendUnavailable = graph_store.ErrBackendUnavailable
)

// BackendError is the shared graph backend error contract.
type BackendError = graph_store.BackendError

// WrapBackendError marks a backend failure without losing its original cause.
func WrapBackendError(op string, err error) error {
	if err == nil {
		return nil
	}
	return graph_store.WrapBackendError("query", op, err)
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
	case errors.Is(err, ErrAmbiguousScope):
		return "ambiguous_scope"
	case errors.Is(err, ErrSearchRootRequired):
		return "search_root_required"
	case errors.Is(err, ErrInvalidHotspotNodeKind):
		return "invalid_hotspot_node_kind"
	case errors.Is(err, ErrInvalidHotspotSort):
		return "invalid_hotspot_sort"
	case errors.Is(err, ErrRevisionMismatch):
		return "revision_mismatch"
	case errors.Is(err, ErrInvalidFlowQuery):
		return ErrorCodeInvalidFlowQuery
	case errors.Is(err, ErrInvalidCatalogQuery):
		return ErrorCodeInvalidCatalogQuery
	default:
		return "internal_error"
	}
}
