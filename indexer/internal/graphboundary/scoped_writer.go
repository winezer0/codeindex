package graphboundary

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/edgemutation"
)

// ScopedWriter is the CodeIndex write boundary for post-parser enrichment.
// Parser results are repaired before Phase 1 writes them. Later resolver and
// enrichment passes can synthesize nodes directly, so they use this wrapper
// to guarantee that every node carries the current repository scope.
type ScopedWriter struct {
	graph_store.ContextGraphWriter
	repoPrefix  string
	workspaceID string
	coordinator graph_store.ContextResolutionCoordinator
	sessions    graph_store.ContextReadSessionProvider
	scopes      graph_store.ScopeRegistry
	nodeQuery   graph_store.ContextNodeQueryReader
	bindings    graph_store.ScopedImportBindingSnapshotReader
}

// NewScopedWriter creates a graph writer that enforces repository scope.
func NewScopedWriter(graph graph_store.ContextGraphWriter, repoPrefix, workspaceID string) *ScopedWriter {
	writer := &ScopedWriter{ContextGraphWriter: graph, repoPrefix: repoPrefix, workspaceID: workspaceID}
	writer.coordinator, _ = graph.(graph_store.ContextResolutionCoordinator)
	writer.sessions, _ = graph.(graph_store.ContextReadSessionProvider)
	writer.scopes, _ = graph.(graph_store.ScopeRegistry)
	writer.nodeQuery, _ = graph.(graph_store.ContextNodeQueryReader)
	writer.bindings, _ = graph.(graph_store.ScopedImportBindingSnapshotReader)
	return writer
}

// ListAllImportBindingsInScopeContext forwards binding snapshots through the scoped graph boundary.
func (w *ScopedWriter) ListAllImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope) ([]graph_store.ImportBinding, error) {
	if w == nil || w.bindings == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return w.bindings.ListAllImportBindingsInScopeContext(ctx, codeScope)
}

func (w *ScopedWriter) AddNodeContext(ctx context.Context, node *basetypes.Node) error {
	if err := NormalizeScopedNode(node, w.repoPrefix, w.workspaceID); err != nil {
		return err
	}
	return w.ContextGraphWriter.AddNodeContext(ctx, node)
}
func (w *ScopedWriter) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	idMap := make(map[string]string, len(nodes))
	var nativeNodes map[string]*basetypes.Node
	for _, node := range nodes {
		oldID := ""
		if node != nil {
			oldID = node.ID
		}
		if err := NormalizeScopedNode(node, w.repoPrefix, w.workspaceID); err != nil {
			return err
		}
		if node != nil && oldID != "" && oldID != node.ID {
			idMap[oldID] = node.ID
		}
		if graph_store.IsScopedNativeNode(node) {
			if nativeNodes == nil {
				nativeNodes = make(map[string]*basetypes.Node)
			}
			nativeNodes[node.ID] = node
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
			edge.SetTargetID(id)
		}
	}
	if err := w.normalizeEdges(ctx, edges, nativeNodes); err != nil {
		return err
	}
	return w.ContextGraphWriter.AddBatchContext(ctx, nodes, edges)
}
func (w *ScopedWriter) AddEdgeContext(ctx context.Context, edge *basetypes.Edge) error {
	if err := w.normalizeEdges(ctx, []*basetypes.Edge{edge}, nil); err != nil {
		return err
	}
	return w.ContextGraphWriter.AddEdgeContext(ctx, edge)
}

// ApplyEdgeMutationContext normalizes every new edge before crossing the scoped write boundary.
func (w *ScopedWriter) ApplyEdgeMutationContext(ctx context.Context, mutation basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error) {
	prepared, err := edgemutation.Prepare(mutation)
	if err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	if err := w.normalizeEdges(ctx, edgemutation.NewEdges(prepared), nil); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	if err := edgemutation.Validate(prepared); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	return w.ContextGraphWriter.ApplyEdgeMutationContext(ctx, prepared)
}

// ReindexEdgeByKeyContext adapts the legacy single-edge API to an explicit replacement.
func (w *ScopedWriter) ReindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, edge *basetypes.Edge) error {
	_, err := w.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{
		Replacements: []basetypes.EdgeReplacement{{OldKey: oldKey, New: edge}},
	})
	return err
}

// ReindexEdgesContext adapts the legacy batch API to explicit replacements.
func (w *ScopedWriter) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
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
func (w *ScopedWriter) AcquireResolution(ctx context.Context) (func(), error) {
	if w.coordinator == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return w.coordinator.AcquireResolution(ctx)
}

// WithContextReadSession preserves transaction-scoped reads for enrichment.
func (w *ScopedWriter) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if w.sessions == nil {
		return fn(w.ContextGraphWriter)
	}
	return w.sessions.WithContextReadSession(ctx, fn)
}

// SnapshotUnresolvedCallsContext forwards the detached call projection.
func (w *ScopedWriter) SnapshotUnresolvedCallsContext(ctx context.Context) ([]*basetypes.Edge, error) {
	return graph_store.ReadUnresolvedCallSnapshot(ctx, w.ContextGraphWriter)
}

// WithContextFactSession forwards fact reads to the underlying backend snapshot.
func (w *ScopedWriter) WithContextFactSession(ctx context.Context, fn func(graph_store.ContextFactReader) error) error {
	return graph_store.WithContextFactSession(ctx, w.ContextGraphWriter, fn)
}
func (w *ScopedWriter) RegisterScopeContext(ctx context.Context, value scope.CodeScope) error {
	if w.scopes == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	return w.scopes.RegisterScopeContext(ctx, value)
}
func (w *ScopedWriter) GetScopeContext(ctx context.Context, scopeID string) (scope.CodeScope, bool, error) {
	if w.scopes == nil {
		return scope.CodeScope{}, false, graph_store.ErrContextReaderUnavailable
	}
	return w.scopes.GetScopeContext(ctx, scopeID)
}
func (w *ScopedWriter) ListScopesContext(ctx context.Context, filter scope.ScopeFilter) ([]scope.CodeScope, error) {
	if w.scopes == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return w.scopes.ListScopesContext(ctx, filter)
}

// QueryNodesContext preserves structured node queries through the scoped write boundary.
func (w *ScopedWriter) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if w.nodeQuery == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return w.nodeQuery.QueryNodesContext(ctx, query)
}

// NormalizeScopedNode applies canonical repository scope to one node.
func NormalizeScopedNode(node *basetypes.Node, repoPrefix, workspaceID string) error {
	if node == nil {
		return nil
	}
	native := node.HasNativeIdentity()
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
	if native {
		basetypes.NormalizeNodeLocation(node)
		node.ID = node.IdentityTarget().NativeNodeID()
	} else {
		node.InitNodeID()
	}
	RemoveNodeScopeMeta(&node.Meta)
	return nil
}

// normalizeEdges obtains the scope of opaque source IDs from the attached or stored nodes.
func (w *ScopedWriter) normalizeEdges(ctx context.Context, edges []*basetypes.Edge, staged map[string]*basetypes.Node) error {
	var nativeEdges []*basetypes.Edge
	var missing []string
	var seen map[string]struct{}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if _, err := basetypes.ParseNativeID(edge.From); err != nil {
			if err := NormalizeScopedEdge(edge, w.repoPrefix, w.workspaceID); err != nil {
				return err
			}
			continue
		}
		nativeEdges = append(nativeEdges, edge)
		if staged[edge.From] != nil {
			continue
		}
		if _, ok := seen[edge.From]; !ok {
			if seen == nil {
				seen = make(map[string]struct{})
			}
			seen[edge.From] = struct{}{}
			missing = append(missing, edge.From)
		}
	}
	var stored map[string]*basetypes.Node
	if len(missing) > 0 {
		var err error
		stored, err = graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, w.ContextGraphWriter, missing)
		if err != nil {
			return err
		}
	}
	for _, edge := range nativeEdges {
		source := staged[edge.From]
		if source == nil {
			source = stored[edge.From]
		}
		if !graph_store.IsScopedNativeNode(source) {
			return fmt.Errorf("%w: missing scoped source node %q", graph_store.ErrPersistedEdgeEndpoint, edge.From)
		}
		ApplySourceScope(edge, scope.CodeScope{WorkspaceID: source.WorkspaceID, RepoPrefix: source.RepoPrefix,
			ProjectID: source.ProjectID, ScopeID: source.ScopeID})
	}
	return nil
}

// ApplySourceScope stamps an edge using its authoritative source scope.
func ApplySourceScope(edge *basetypes.Edge, source scope.CodeScope) {
	if target, unresolved := edge.UnresolvedTargetInfo(); unresolved && target.ScopeID == "" && !basetypes.IsExternalEdge(edge) {
		edge.RescopeTarget(source.ScopeID)
	}
	ApplyScopeMeta(&edge.Meta, source.RepoPrefix, source.WorkspaceID, source.ProjectID, source.ScopeID)
}

// NormalizeScopedEdge applies source scope metadata without rewriting external target scope.
func NormalizeScopedEdge(edge *basetypes.Edge, repoPrefix, workspaceID string) error {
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
		edge.RescopeTarget(scopeID)
	}
	if projectID == "" {
		projectID = "."
	}
	ApplyScopeMeta(&edge.Meta, repoPrefix, workspaceID, projectID, scopeID)
	return nil
}

// ApplyScopeMeta writes canonical scope metadata to an edge.
func ApplyScopeMeta(meta *map[string]any, repoPrefix, workspaceID, projectID, scopeID string) {
	if projectID == "" {
		projectID = "."
	}
	if *meta == nil {
		*meta = make(map[string]any)
	}
	(*meta)[basetypes.MetaRepoPrefix] = repoPrefix
	(*meta)[basetypes.MetaWorkspaceID] = workspaceID
	(*meta)[basetypes.MetaScopeID] = scopeID
	(*meta)[basetypes.MetaProjectID] = projectID
}

// RemoveNodeScopeMeta removes transient scope metadata before canonical ID creation.
func RemoveNodeScopeMeta(meta *map[string]any) {
	if meta == nil || *meta == nil {
		return
	}
	delete(*meta, basetypes.MetaRepoPrefix)
	delete(*meta, basetypes.MetaWorkspaceID)
	delete(*meta, basetypes.MetaProjectID)
	delete(*meta, basetypes.MetaScopeID)
}

var _ graph_store.ContextGraphWriter = (*ScopedWriter)(nil)
var _ graph_store.ContextResolutionCoordinator = (*ScopedWriter)(nil)
var _ graph_store.ContextNodeQueryReader = (*ScopedWriter)(nil)
var _ graph_store.ContextReadSessionProvider = (*ScopedWriter)(nil)
var _ graph_store.ScopeRegistry = (*ScopedWriter)(nil)

// PersistConstValues writes parser constant facts after scoped node identities exist.
func PersistConstValues(ctx context.Context, graph graph_store.ContextGraphWriter, scopeID, file string, facts []*basetypes.ConstValue) error {
	writer, ok := graph.(graph_store.ContextConstantValueWriter)
	if !ok {
		return graph_store.ErrConstantValueWriterUnavailable
	}
	rows := make([]graph_store.ConstantValueRow, 0, len(facts))
	for _, fact := range facts {
		if fact == nil {
			continue
		}
		rows = append(rows, graph_store.ConstantValueRow{NodeID: fact.NodeID, FilePath: fact.FilePath, Value: fact.Value})
	}
	return writer.ReplaceConstantValuesContext(ctx, scopeID, file, rows)
}

// ApplyGraphRewriteContext forwards a revision-bound rewrite to the storage authority.
func (w *ScopedWriter) ApplyGraphRewriteContext(ctx context.Context, rewrite graph_store.GraphRewrite) error {
	writer, ok := w.ContextGraphWriter.(graph_store.ContextGraphRewriter)
	if !ok {
		return graph_store.ErrGraphRewriteUnavailable
	}
	return writer.ApplyGraphRewriteContext(ctx, rewrite)
}
