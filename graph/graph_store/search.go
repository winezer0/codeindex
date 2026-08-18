package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// SymbolQuery describes a bounded, storage-backed text search.
type SymbolQuery struct {
	Query      string
	Limit      int
	RepoPrefix string
	Language   string
	Kinds      []basetypes.NodeKind
}

// ContextSymbolSearcher provides cancellable, filtered symbol text search.
type ContextSymbolSearcher interface {
	SearchSymbolsContext(context.Context, SymbolQuery) ([]SymbolHit, error)
}

// ContextSearchIndexCapability reports whether the backing store has a usable text index.
type ContextSearchIndexCapability interface {
	SearchIndexAvailableContext(context.Context) (bool, error)
}
