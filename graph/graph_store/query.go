package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// NodeQuery describes a storage-level node search. Empty filters are ignored;
// Limit zero means no limit and Offset is clamped to zero by implementations.
type NodeQuery struct {
	Text          string
	Kinds         []string
	Languages     []string
	Packages      []string
	RepoPrefixes  []string
	WorkspaceIDs  []string
	RepositoryIDs []string
	ProjectIDs    []string
	ScopeIDs      []string
	Limit         int
	Offset        int
}

// ContextNodeQueryReader is the cancellable capability for pushing structured
// node filtering and pagination into the storage backend.
type ContextNodeQueryReader interface {
	QueryNodesContext(context.Context, NodeQuery) ([]*basetypes.Node, error)
}
