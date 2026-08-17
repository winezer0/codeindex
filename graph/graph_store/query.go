package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// NodeQuery describes a storage-level node search. Empty filters are ignored;
// Limit zero means no limit and Offset is clamped to zero by implementations.
type NodeQuery struct {
	Text         string
	Kinds        []string
	Languages    []string
	Packages     []string
	RepoPrefixes []string
	Limit        int
	Offset       int
}

// NodeQueryReader is an optional capability for pushing structured node
// filtering and pagination into the storage backend.
type NodeQueryReader interface {
	QueryNodes(query NodeQuery) []*basetypes.Node
}

// ContextNodeQueryReader is the cancellable form of NodeQueryReader.
type ContextNodeQueryReader interface {
	QueryNodesContext(context.Context, NodeQuery) ([]*basetypes.Node, error)
}
