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
