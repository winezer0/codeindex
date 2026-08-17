package toolscontract

import "errors"

var (
	// ErrNilStore indicates that a query service has no graph store.
	ErrNilStore = errors.New("nil graph store")
	// ErrEmptyQuery indicates that a required query argument is empty.
	ErrEmptyQuery = errors.New("empty query")
	// ErrNodeNotFound indicates that a query target could not be resolved.
	ErrNodeNotFound = errors.New("node not found")
	// ErrSearchRootRequired indicates that raw text search has no configured repository root.
	ErrSearchRootRequired = errors.New("search root required")
)
