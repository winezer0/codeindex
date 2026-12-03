package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type factSnapshot struct {
	graph_store.ScopedImportBindingSnapshotReader
	nodes []*basetypes.Node
	edges []*basetypes.Edge
}

// WithContextFactSession captures primary facts for consumers that own their lookup indexes.
func (g *Graph) WithContextFactSession(ctx context.Context, fn func(graph_store.ContextFactReader) error) error {
	if fn == nil || g == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	bindings := &Graph{}
	nodes, edges, err := g.captureFacts(ctx, bindings)
	if err != nil {
		return err
	}
	if err := bindings.validateNodesForWrite(nodes); err != nil {
		return err
	}
	if bindings.scopedMode() {
		nodeByID := make(map[string]*basetypes.Node, len(nodes))
		for _, node := range nodes {
			if node != nil {
				nodeByID[node.ID] = node
			}
		}
		if err := graph_store.ValidateScopedEdgeEndpoints(nodeByID, edges); err != nil {
			return err
		}
	} else if err := graph_store.ValidatePersistedEdges(edges); err != nil {
		return err
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	return fn(&factSnapshot{ScopedImportBindingSnapshotReader: bindings, nodes: nodes, edges: edges})
}

// captureFacts releases the source lock before validation and consumer work.
func (g *Graph) captureFacts(ctx context.Context, bindings *Graph) ([]*basetypes.Node, []*basetypes.Edge, error) {
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	nodes, edges, err := g.snapshotStructure(ctx)
	if err != nil {
		return nil, nil, err
	}
	bindings.copyBindingStateFrom(g)
	return nodes, edges, contextErr(ctx)
}

// AllNodesContext returns the detached primary nodes.
func (s *factSnapshot) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	return s.nodes, contextErr(ctx)
}

// AllEdgesContext returns the detached primary edges.
func (s *factSnapshot) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	return s.edges, contextErr(ctx)
}

// NodesByKindContext filters primary nodes by kind.
func (s *factSnapshot) NodesByKindContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	var nodes []*basetypes.Node
	for _, node := range s.nodes {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		if node != nil && node.Kind == kind {
			nodes = append(nodes, node)
		}
	}
	return nodes, contextErr(ctx)
}
