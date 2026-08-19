package indexer

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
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
	return writer
}

func (w *scopedWriter) AddNodeContext(ctx context.Context, node *basetypes.Node) error {
	normalizeScopedNode(node, w.repoPrefix, w.workspaceID)
	return w.ContextGraphWriter.AddNodeContext(ctx, node)
}

func (w *scopedWriter) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	for _, node := range nodes {
		normalizeScopedNode(node, w.repoPrefix, w.workspaceID)
	}
	for _, edge := range edges {
		normalizeScopedEdge(edge, w.repoPrefix, w.workspaceID)
	}
	return w.ContextGraphWriter.AddBatchContext(ctx, nodes, edges)
}

func (w *scopedWriter) AddEdgeContext(ctx context.Context, edge *basetypes.Edge) error {
	normalizeScopedEdge(edge, w.repoPrefix, w.workspaceID)
	return w.ContextGraphWriter.AddEdgeContext(ctx, edge)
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

func normalizeScopedNode(node *basetypes.Node, repoPrefix, workspaceID string) {
	if node == nil {
		return
	}
	if node.RepoPrefix == "" {
		node.RepoPrefix = repoPrefix
	}
	if node.WorkspaceID == "" {
		node.WorkspaceID = workspaceID
	}
	if node.ProjectID == "" {
		node.ProjectID = "."
	}
	applyScopeMeta(&node.Meta, node.RepoPrefix, node.WorkspaceID, node.ProjectID)
}

func normalizeScopedEdge(edge *basetypes.Edge, repoPrefix, workspaceID string) {
	if edge == nil {
		return
	}
	applyScopeMeta(&edge.Meta, repoPrefix, workspaceID, ".")
}

var _ graph_store.ContextGraphWriter = (*scopedWriter)(nil)
var _ graph_store.ContextResolutionCoordinator = (*scopedWriter)(nil)
var _ graph_store.ContextReadSessionProvider = (*scopedWriter)(nil)
