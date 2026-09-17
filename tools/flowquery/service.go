// Package flowquery implements profile-driven graph flow queries.
package flowquery

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
)

// TraversalProvider returns the revision-scoped traversal engine owned by the
// composition root.
type TraversalProvider func(context.Context) (graphquery.TraversalQuery, error)

// Service owns flow-query policy, traversal, scope enforcement, and projection.
type Service struct {
	store     graph_store.ContextReader
	traversal TraversalProvider
}

// New creates a profile-driven flow-query service.
func New(store graph_store.ContextReader, traversal TraversalProvider) (*Service, error) {
	if store == nil {
		return nil, errors.New("flowquery: nil graph store")
	}
	if traversal == nil {
		return nil, errors.New("flowquery: nil traversal provider")
	}
	return &Service{store: store, traversal: traversal}, nil
}
