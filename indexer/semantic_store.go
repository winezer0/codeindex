package indexer

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/memstore"
)

type semanticStore struct {
	graph_store.ContextGraphWriter
	coordinator graph_store.ContextResolutionCoordinator
}

func newSemanticStore(graph graph_store.ContextGraphWriter) (memstore.ContextStore, error) {
	coordinator, ok := graph.(graph_store.ContextResolutionCoordinator)
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return semanticStore{ContextGraphWriter: graph, coordinator: coordinator}, nil
}

func (s semanticStore) AcquireResolution(ctx context.Context) (func(), error) {
	return s.coordinator.AcquireResolution(ctx)
}

var _ memstore.ContextStore = semanticStore{}
