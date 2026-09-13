package indexer

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/parser/modelutils/edgemutation"
)

// scopedWriter is the CodeIndex write boundary for post-parser enrichment.
// Parser results are repaired before Phase 1 writes them. Later resolver and
// enrichment passes can synthesize nodes directly, so they use this wrapper
// to guarantee that every node carries the current repository scope.
type scopedWriter struct {
	graph_store.ContextGraphWriter
	repoPrefix  string
	workspaceID string
	coordinator graph_store.ContextResolutionCoordinator
	sessions    graph_store.ContextReadSessionProvider
	scopes      graph_store.ScopeRegistry
	nodeQuery   graph_store.ContextNodeQueryReader
	bindings    graph_store.ScopedImportBindingSnapshotReader
}

func (idx *Indexer) scopedGraph() graph_store.ContextGraphWriter {
	if idx == nil {
		return nil
	}
	if idx.graph == nil || idx.prectx == nil {
		return idx.graph
	}
	writer := &scopedWriter{
		ContextGraphWriter: idx.graph,
		repoPrefix:         idx.prectx.Repo.RepoPrefix,
		workspaceID:        idx.prectx.Repo.WorkspaceID,
	}
	writer.coordinator, _ = idx.graph.(graph_store.ContextResolutionCoordinator)
	writer.sessions, _ = idx.graph.(graph_store.ContextReadSessionProvider)
	writer.scopes, _ = idx.graph.(graph_store.ScopeRegistry)
	writer.nodeQuery, _ = idx.graph.(graph_store.ContextNodeQueryReader)
	writer.bindings, _ = idx.graph.(graph_store.ScopedImportBindingSnapshotReader)
	return writer
}

// ListAllImportBindingsInScopeContext forwards binding snapshots through the scoped graph boundary.
func (w *scopedWriter) ListAllImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope) ([]graph_store.ImportBinding, error) {
	if w == nil || w.bindings == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return w.bindings.ListAllImportBindingsInScopeContext(ctx, codeScope)
}

// ScopedGraph exposes the current repository-scoped write boundary to callers
// that run enrichment outside the Indexer pipeline.
func (idx *Indexer) ScopedGraph() (memstore.ContextStore, error) {
	return newSemanticStore(idx.scopedGraph())
}
func (w *scopedWriter) AddNodeContext(ctx context.Context, node *basetypes.Node) error {
	if err := normalizeScopedNode(node, w.repoPrefix, w.workspaceID); err != nil {
		return err
	}
	return w.ContextGraphWriter.AddNodeContext(ctx, node)
}
func (w *scopedWriter) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	idMap := make(map[string]string, len(nodes))
	for _, node := range nodes {
		oldID := ""
		if node != nil {
			oldID = node.ID
		}
		if err := normalizeScopedNode(node, w.repoPrefix, w.workspaceID); err != nil {
			return err
		}
		if node != nil && oldID != "" && oldID != node.ID {
			idMap[oldID] = node.ID
		}
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if id, ok := idMap[edge.From]; ok {
			edge.From = id
		}
		if id, ok := idMap[edge.To]; ok {
			edge.To = id
		}
		if err := normalizeScopedEdge(edge, w.repoPrefix, w.workspaceID); err != nil {
			return err
		}
	}
	return w.ContextGraphWriter.AddBatchContext(ctx, nodes, edges)
}
func (w *scopedWriter) AddEdgeContext(ctx context.Context, edge *basetypes.Edge) error {
	if err := normalizeScopedEdge(edge, w.repoPrefix, w.workspaceID); err != nil {
		return err
	}
	return w.ContextGraphWriter.AddEdgeContext(ctx, edge)
}

// ApplyEdgeMutationContext normalizes every new edge before crossing the scoped write boundary.
func (w *scopedWriter) ApplyEdgeMutationContext(ctx context.Context, mutation basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error) {
	prepared, err := edgemutation.Prepare(mutation)
	if err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	for _, edge := range edgemutation.NewEdges(prepared) {
		if err := normalizeScopedEdge(edge, w.repoPrefix, w.workspaceID); err != nil {
			return basetypes.EdgeMutationResult{}, err
		}
	}
	if err := edgemutation.Validate(prepared); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	return w.ContextGraphWriter.ApplyEdgeMutationContext(ctx, prepared)
}

// ReindexEdgeByKeyContext adapts the legacy single-edge API to an explicit replacement.
func (w *scopedWriter) ReindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, edge *basetypes.Edge) error {
	_, err := w.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{
		Replacements: []basetypes.EdgeReplacement{{OldKey: oldKey, New: edge}},
	})
	return err
}

// ReindexEdgesContext adapts the legacy batch API to explicit replacements.
func (w *scopedWriter) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	normalized, err := graph_store.NormalizeEdgeReindexes(batch)
	if err != nil {
		return err
	}
	if _, err := w.ApplyEdgeMutationContext(ctx, graph_store.EdgeMutationFromReindexes(normalized)); err != nil {
		return err
	}
	graph_store.CommitReindexOriginals(normalized)
	return nil
}

// AcquireResolution preserves the optional coordination capability required
// by resolver and enrichment pipelines when the underlying graph supports it.
func (w *scopedWriter) AcquireResolution(ctx context.Context) (func(), error) {
	if w.coordinator == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return w.coordinator.AcquireResolution(ctx)
}

// WithContextReadSession preserves transaction-scoped reads for enrichment.
func (w *scopedWriter) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if w.sessions == nil {
		return fn(w.ContextGraphWriter)
	}
	return w.sessions.WithContextReadSession(ctx, fn)
}
func (w *scopedWriter) RegisterScopeContext(ctx context.Context, value scope.CodeScope) error {
	if w.scopes == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	return w.scopes.RegisterScopeContext(ctx, value)
}
func (w *scopedWriter) GetScopeContext(ctx context.Context, scopeID string) (scope.CodeScope, bool, error) {
	if w.scopes == nil {
		return scope.CodeScope{}, false, graph_store.ErrContextReaderUnavailable
	}
	return w.scopes.GetScopeContext(ctx, scopeID)
}
func (w *scopedWriter) ListScopesContext(ctx context.Context, filter scope.ScopeFilter) ([]scope.CodeScope, error) {
	if w.scopes == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return w.scopes.ListScopesContext(ctx, filter)
}

// QueryNodesContext preserves structured node queries through the scoped write boundary.
func (w *scopedWriter) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if w.nodeQuery == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return w.nodeQuery.QueryNodesContext(ctx, query)
}
func normalizeScopedNode(node *basetypes.Node, repoPrefix, workspaceID string) error {
	if node == nil {
		return nil
	}
	node.RepoPrefix = repoPrefix
	node.WorkspaceID = workspaceID
	if node.ProjectID == "" {
		node.ProjectID = "."
	}
	var err error
	node.ScopeID, err = scope.BuildScopeID(workspaceID, repoPrefix, node.ProjectID)
	if err != nil {
		return err
	}
	node.InitNodeID()
	removeNodeScopeMeta(&node.Meta)
	return nil
}
func normalizeScopedEdge(edge *basetypes.Edge, repoPrefix, workspaceID string) error {
	if edge == nil {
		return nil
	}
	// Edge scope belongs to its canonical source node. Targets may belong to a
	// nested or another project scope, so never force them into the root scope.
	from := basetypes.ToNodeFromID(edge.From)
	scopeID := from.ScopeID
	projectID := from.ProjectID
	if scopeID == "" {
		var err error
		scopeID, err = scope.BuildScopeID(workspaceID, repoPrefix, ".")
		if err != nil {
			return err
		}
		projectID = "."
		if target := basetypes.ToNodeFromID(edge.To); target.ID != "" && target.ScopeID != scopeID {
			edge.To = basetypes.RescopeToNodeID(edge.To, scopeID)
		}
	}
	if projectID == "" {
		projectID = "."
	}
	applyScopeMeta(&edge.Meta, repoPrefix, workspaceID, projectID, scopeID)
	return nil
}

var _ graph_store.ContextGraphWriter = (*scopedWriter)(nil)
var _ graph_store.ContextResolutionCoordinator = (*scopedWriter)(nil)
var _ graph_store.ContextNodeQueryReader = (*scopedWriter)(nil)
var _ graph_store.ContextReadSessionProvider = (*scopedWriter)(nil)
var _ graph_store.ScopeRegistry = (*scopedWriter)(nil)
