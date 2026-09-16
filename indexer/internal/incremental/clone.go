package incremental

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// CloneGraph builds an isolated in-memory graph from a graph backend,
// preserving scopes, sidecars, and scoped import bindings.
func CloneGraph(ctx context.Context, source graph_store.ContextGraphWriter) (*graph_memory.Graph, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if source == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	if graph, ok := source.(*graph_memory.Graph); ok {
		return graph.CloneContext(ctx)
	}
	var nodes []*basetypes.Node
	var edges []*basetypes.Edge
	var err error
	if snapshotReader, ok := source.(graph_store.ContextProjectionSnapshotReader); ok {
		nodes, edges, err = snapshotReader.ProjectionInputsContext(ctx)
	} else {
		nodes, err = graph_store.ReadAllNodesStrict(ctx, source)
		if err == nil {
			edges, err = graph_store.ReadAllEdgesStrict(ctx, source)
		}
	}
	if err != nil {
		return nil, err
	}
	stage := graph_memory.New()
	if registry, ok := source.(graph_store.ScopeRegistry); ok {
		scopes, err := registry.ListScopesContext(ctx, scope.ScopeFilter{})
		if err != nil {
			return nil, err
		}
		for _, value := range scopes {
			if err := stage.RegisterScopeContext(ctx, value); err != nil {
				return nil, err
			}
		}
	}
	clonedNodes := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		clonedNodes = append(clonedNodes, graph_store.CloneNode(node))
	}
	clonedEdges := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		clonedEdges = append(clonedEdges, graph_store.CloneEdge(edge))
	}
	if err := stage.AddBatchContext(ctx, clonedNodes, clonedEdges); err != nil {
		return nil, err
	}
	if reader, ok := source.(graph_store.ContextSidecarSnapshotReader); ok {
		snapshot, err := reader.SidecarSnapshotContext(ctx)
		if err != nil {
			return nil, err
		}
		if err := stage.ApplySidecarSnapshotContext(ctx, snapshot); err != nil {
			return nil, err
		}
	}
	reader, ok := source.(graph_store.ScopedImportBindingSnapshotReader)
	if !ok {
		return stage, nil
	}
	registry, ok := source.(graph_store.ScopeRegistry)
	if !ok {
		return stage, nil
	}
	scopes, err := registry.ListScopesContext(ctx, scope.ScopeFilter{})
	if err != nil {
		return nil, err
	}
	for _, codeScope := range scopes {
		bindings, err := reader.ListAllImportBindingsInScopeContext(ctx, codeScope)
		if err != nil {
			return nil, err
		}
		for _, binding := range bindings {
			if err := stage.UpsertImportBindingsInScopeContext(ctx, []graph_store.ImportBinding{binding}); err != nil {
				return nil, err
			}
		}
	}
	return stage, nil
}
