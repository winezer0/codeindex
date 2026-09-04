package graph_store

import (
	"context"
)

// BackendIdentity identifies a graph backend without exposing its concrete package.
type BackendIdentity interface {
	BackendName() string
}

// Store is the unified persistence interface.
//
// All reads and mutations go through their cancellation-aware Context methods.
type Store interface {
	ContextReader
	MutationWriter
	AcquireResolution(context.Context) (release func(), err error)
}

// ContextGraphWriter is the narrow graph contract for workflows that read
// graph state and persist derived mutations.
type ContextGraphWriter interface {
	ContextReader
	MutationWriter
}

// ContextResolutionCoordinator serializes resolver mutations without exposing
// the complete persistence store.
type ContextResolutionCoordinator interface {
	AcquireResolution(context.Context) (release func(), err error)
}
