package traverse

import (
	"context"
	"errors"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type overlayCatalogReader struct {
	*graph_memory.Graph
	queries  []graph_store.NodeQuery
	queryErr error
	batchErr error
}

// AllNodesContext rejects whole-graph materialization through the overlay catalog.
func (r *overlayCatalogReader) AllNodesContext(context.Context) ([]*basetypes.Node, error) {
	return nil, errors.New("unexpected complete catalog read")
}

// QueryNodesContext records the bounded base page used in the merge.
func (r *overlayCatalogReader) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	r.queries = append(r.queries, query)
	if r.queryErr != nil {
		return nil, r.queryErr
	}
	return r.Graph.QueryNodesContext(ctx, query)
}

// GetNodesByIDsContext preserves failures while checking overlay-only identities.
func (r *overlayCatalogReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	if r.batchErr != nil {
		return nil, r.batchErr
	}
	return r.Graph.GetNodesByIDsContext(ctx, ids)
}

// TestOverlayCatalogNodePagination retains stable filtering and pages without a complete base read.
func TestOverlayCatalogNodePagination(t *testing.T) {
	base := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	require.NoError(t, err)
	otherScopeID, err := scope.BuildScopeID("workspace", "repo", "other")
	require.NoError(t, err)
	nodes := []*basetypes.Node{
		{ID: "a", Kind: basetypes.KindFile, FilePath: "a.go", Language: basetypes.LanguageGo, ScopeID: "scope", PkgName: "app"},
		{ID: "c", Kind: basetypes.KindFunction, FilePath: "c.go", Language: basetypes.LanguageGo, ScopeID: "scope", PkgName: "app"},
		{ID: "e", Kind: basetypes.KindFile, FilePath: "e.go", Language: basetypes.LanguageGo, ScopeID: "scope", PkgName: "app"},
	}
	for _, node := range nodes {
		node.WorkspaceID, node.RepoPrefix, node.ProjectID = "workspace", "repo", "project"
		node.ScopeID = scopeID
		node.Name, node.ID = node.ID, ""
		node.InitNodeID()
	}
	require.NoError(t, base.AddBatchContext(t.Context(), nodes, nil))
	extra := []*basetypes.Node{
		{ID: "0", Kind: basetypes.KindFile, FilePath: "zero.go", Language: basetypes.LanguageGo, ScopeID: "scope", PkgName: "app"},
		{ID: "b", Kind: basetypes.KindFile, FilePath: "b.go", Language: basetypes.LanguageGo, ScopeID: "scope", PkgName: "app"},
		{ID: "z", Kind: basetypes.KindFile, FilePath: "z.go", Language: basetypes.LanguageGo, ScopeID: "scope", PkgName: "app"},
		{ID: "foreign", Kind: basetypes.KindFile, Language: basetypes.LanguagePython, ScopeID: "other", PkgName: "foreign"},
		{ID: "a", Kind: basetypes.KindMethod, FilePath: "changed.go", Language: basetypes.LanguagePython, ScopeID: "other"},
	}
	for _, node := range extra {
		node.WorkspaceID, node.RepoPrefix, node.ProjectID = "workspace", "repo", "project"
		if node.ScopeID == "other" {
			node.ProjectID, node.ScopeID = "other", otherScopeID
		} else {
			node.ScopeID = scopeID
		}
		node.Name, node.ID = node.ID, ""
		node.InitNodeID()
	}
	// The duplicate observation cannot change the persisted node's canonical identity fields.
	extra[len(extra)-1].ID = nodes[0].ID
	reader := &overlayCatalogReader{Graph: base}
	overlay, err := newFactsOverlayReader(reader, EnrichedFactSet{Nodes: extra})
	require.NoError(t, err)
	persisted, err := base.AllNodesContext(t.Context())
	require.NoError(t, err)
	canonical, err := mergeOverlayNodes(persisted, extra)
	require.NoError(t, err)
	for _, filter := range []graph_store.NodeQuery{
		{}, {Kinds: []string{string(basetypes.KindFile)}}, {ScopeIDs: []string{scopeID}, Packages: []string{"APP"}},
		{Languages: []string{basetypes.LanguagePython}}, {FilePaths: []string{"a.go"}}, {Text: "absent"},
		{IdentityOnly: true}, {IdentityOnly: true, ScopeIDs: []string{scopeID}},
	} {
		for _, offset := range []int{-1, 0, 1, 2, 4, 6, 8, 100000} {
			for _, limit := range []int{0, 1, 2, 8} {
				filter.Offset, filter.Limit = offset, limit
				want := expectedOverlayCatalogPage(canonical, filter)
				got, err := overlay.QueryNodesContext(t.Context(), filter)
				require.NoError(t, err)
				require.Equal(t, len(want), len(got), "query=%+v", filter)
				if len(want) > 0 {
					require.Equal(t, want, got, "query=%+v", filter)
				}
			}
		}
	}
	for _, query := range reader.queries {
		require.LessOrEqual(t, query.Limit, 8+len(extra))
	}
	// Offset-zero pages must place added nodes on either side of base nodes without duplicating base IDs.
	page, err := overlay.QueryNodesContext(t.Context(), graph_store.NodeQuery{ScopeIDs: []string{scopeID}, Kinds: []string{string(basetypes.KindFile)}, Limit: 8})
	require.NoError(t, err)
	ids := make([]string, 0, len(page))
	for _, node := range page {
		ids = append(ids, node.Name)
	}
	require.Equal(t, []string{"0", "a", "b", "e", "z"}, ids)
}

// expectedOverlayCatalogPage applies the shared order to an already merged test snapshot.
// Re-persisting overlay nodes would normalize their metadata and change the evidence being compared.
func expectedOverlayCatalogPage(nodes []*basetypes.Node, query graph_store.NodeQuery) []*basetypes.Node {
	selected := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if graph_store.NodeMatchesQuery(node, query) {
			selected = append(selected, node)
		}
	}
	sort.SliceStable(selected, func(i, j int) bool { return graph_store.NodeQueryLessFor(query, selected[i], selected[j]) })
	start := min(max(query.Offset, 0), len(selected))
	end := len(selected)
	if query.Limit > 0 {
		end = start + min(query.Limit, end-start)
	}
	page := selected[start:end]
	if query.IdentityOnly {
		for i, node := range page {
			page[i] = graph_store.CatalogNodeIdentity(node)
		}
	}
	return page
}

type unsupportedOverlayCatalogReader struct{ graph_store.ContextQueryReader }

// TestOverlayCatalogErrors preserves unsupported capability, batch failure, query failure, and cancellation.
func TestOverlayCatalogErrors(t *testing.T) {
	base := graph_memory.New()
	unsupported, err := newFactsOverlayReader(unsupportedOverlayCatalogReader{base}, EnrichedFactSet{})
	require.NoError(t, err)
	_, err = unsupported.QueryNodesContext(t.Context(), graph_store.NodeQuery{})
	require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
	failure := errors.New("catalog read failed")
	for _, reader := range []*overlayCatalogReader{{Graph: base, batchErr: failure}, {Graph: base, queryErr: failure}} {
		overlay, err := newFactsOverlayReader(reader, EnrichedFactSet{})
		require.NoError(t, err)
		_, err = overlay.QueryNodesContext(t.Context(), graph_store.NodeQuery{Limit: 1})
		require.ErrorIs(t, err, failure)
	}
	overlay, err := newFactsOverlayReader(base, EnrichedFactSet{})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = overlay.QueryNodesContext(ctx, graph_store.NodeQuery{})
	require.ErrorIs(t, err, context.Canceled)
}
