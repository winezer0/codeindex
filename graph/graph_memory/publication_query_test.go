package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestPublicationQueryIndexes validates every query index before and after release.
func TestPublicationQueryIndexes(t *testing.T) {
	g, s, nodes, edge := publicationFixture(t)
	ctx := t.Context()
	byQual, err := g.GetNodesByQualNamesContext(ctx, []string{"", nodes[0].QualName, nodes[0].QualName, "missing"})
	require.NoError(t, err)
	require.Equal(t, map[string]*basetypes.Node{nodes[0].QualName: nodes[0]}, byQual)
	byName, err := g.FindNodesByNamesContext(ctx, []string{"", nodes[0].Name, nodes[0].Name, "missing"})
	require.NoError(t, err)
	require.Equal(t, map[string][]*basetypes.Node{nodes[0].Name: {nodes[0]}}, byName)
	for _, search := range []struct {
		text  string
		limit int
		want  []*basetypes.Node
	}{{"", 0, nil}, {"absent", 0, nil}, {"CALL", 0, nodes[:1]}, {"call", 1, nodes[:1]}} {
		found, err := g.FindNodesByNameContainingContext(ctx, search.text, search.limit)
		require.NoError(t, err)
		require.Equal(t, search.want, found)
	}
	out, err := g.GetOutEdgesByNodeIDsContext(ctx, []string{"", nodes[0].ID, nodes[0].ID, "missing"})
	require.NoError(t, err)
	require.Equal(t, map[string][]*basetypes.Edge{nodes[0].ID: {edge}, "missing": {}}, out)
	in, err := g.GetInEdgesByNodeIDsContext(ctx, []string{"", nodes[1].ID, "missing"})
	require.NoError(t, err)
	require.Equal(t, map[string][]*basetypes.Edge{nodes[1].ID: {edge}, "missing": {}}, in)
	methods, relations, err := g.MethodDispatchInputsContext(ctx)
	require.NoError(t, err)
	require.Equal(t, nodes[1:2], methods)
	require.Empty(t, relations)
	kindNodes, err := g.NodesByKindContext(ctx, basetypes.KindMethod)
	require.NoError(t, err)
	require.Equal(t, nodes[1:2], kindNodes)
	kindEdges, err := g.EdgesByKindContext(ctx, basetypes.EdgeCalls)
	require.NoError(t, err)
	require.Equal(t, []*basetypes.Edge{edge}, kindEdges)
	fileNodes, fileEdges, err := g.GetFileSubGraphContext(ctx, "main.go")
	require.NoError(t, err)
	require.ElementsMatch(t, nodes, fileNodes)
	require.Equal(t, []*basetypes.Edge{edge}, fileEdges)
	for _, file := range []string{"", "missing.go"} {
		n, e, err := g.GetFileSubGraphContext(ctx, file)
		require.NoError(t, err)
		require.Empty(t, n)
		require.Empty(t, e)
	}
	fans, err := g.NodeFanCountsContext(ctx, []string{"", "missing", nodes[0].ID, nodes[0].ID, nodes[1].ID}, []basetypes.EdgeKind{basetypes.EdgeCalls}, []basetypes.EdgeKind{basetypes.EdgeCalls})
	require.NoError(t, err)
	require.Equal(t, []graph_store.NodeFanRow{{NodeID: nodes[0].ID, FanOut: 1}, {NodeID: nodes[1].ID, FanIn: 1}}, fans)
	fans, err = g.NodeFanCountsContext(ctx, []string{nodes[0].ID}, nil, nil)
	require.NoError(t, err)
	require.Equal(t, []graph_store.NodeFanRow{{NodeID: nodes[0].ID}}, fans)
	scopes, err := g.ListProjectScopesContext(ctx)
	require.NoError(t, err)
	require.Equal(t, []graph_store.ProjectScope{{WorkspaceID: s.WorkspaceID, RepoPrefix: s.RepoPrefix, ProjectID: s.ProjectID, ScopeID: s.ScopeID, Language: basetypes.LanguageGo, NodeCount: 3}}, scopes)
	g.ReleaseSnapshot()
	byQual, err = g.GetNodesByQualNamesContext(ctx, []string{nodes[0].QualName})
	require.NoError(t, err)
	require.Empty(t, byQual)
	byName, err = g.FindNodesByNamesContext(ctx, []string{nodes[0].Name})
	require.NoError(t, err)
	require.Empty(t, byName)
	fileNodes, fileEdges, err = g.GetFileSubGraphContext(ctx, "main.go")
	require.NoError(t, err)
	require.Empty(t, fileNodes)
	require.Empty(t, fileEdges)
}

// TestPublicationQueriesRejectCancelledContext checks cancellation at public query boundaries.
func TestPublicationQueriesRejectCancelledContext(t *testing.T) {
	g := New()
	queries := map[string]func(context.Context) error{
		"nodes": func(ctx context.Context) error { _, err := g.AllNodesContext(ctx); return err },
		"edges": func(ctx context.Context) error { _, err := g.AllEdgesContext(ctx); return err },
		"out_batch": func(ctx context.Context) error {
			_, err := g.GetOutEdgesByNodeIDsContext(ctx, []string{"id"})
			return err
		},
		"in_batch": func(ctx context.Context) error {
			_, err := g.GetInEdgesByNodeIDsContext(ctx, []string{"id"})
			return err
		},
		"dispatch":        func(ctx context.Context) error { _, _, err := g.MethodDispatchInputsContext(ctx); return err },
		"stats":           func(ctx context.Context) error { _, err := g.StatsContext(ctx); return err },
		"repo_stats":      func(ctx context.Context) error { _, err := g.RepoStatsContext(ctx); return err },
		"qualified":       func(ctx context.Context) error { _, err := g.GetNodeByQualNameContext(ctx, "name"); return err },
		"qualified_batch": func(ctx context.Context) error { _, err := g.GetNodesByQualNamesContext(ctx, nil); return err },
		"name":            func(ctx context.Context) error { _, err := g.FindNodesByNameContext(ctx, "name"); return err },
		"name_batch":      func(ctx context.Context) error { _, err := g.FindNodesByNamesContext(ctx, nil); return err },
		"name_contains": func(ctx context.Context) error {
			_, err := g.FindNodesByNameContainingContext(ctx, "name", 1)
			return err
		},
		"file":       func(ctx context.Context) error { _, err := g.GetFileNodesContext(ctx, "file.go"); return err },
		"file_graph": func(ctx context.Context) error { _, _, err := g.GetFileSubGraphContext(ctx, "file.go"); return err },
		"kind_nodes": func(ctx context.Context) error { _, err := g.NodesByKindContext(ctx, basetypes.KindMethod); return err },
		"kind_edges": func(ctx context.Context) error { _, err := g.EdgesByKindContext(ctx, basetypes.EdgeCalls); return err },
		"unresolved": func(ctx context.Context) error { _, err := g.EdgesWithUnresolvedTargetContext(ctx); return err },
		"revisions":  func(ctx context.Context) error { _, err := g.EdgeIdentityRevisionsContext(ctx); return err },
		"verify":     g.VerifyEdgeIdentitiesContext,
		"fan":        func(ctx context.Context) error { _, err := g.NodeFanCountsContext(ctx, nil, nil, nil); return err },
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for name, query := range queries {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, query(ctx), context.Canceled)
			require.ErrorIs(t, query(nil), graph_store.ErrNilContext)
		})
	}
}

// TestSnapshotNodeRemovalCleansIndexes verifies removal after an isolated graph clone.
func TestSnapshotNodeRemovalCleansIndexes(t *testing.T) {
	g, s, nodes, _ := publicationFixture(t)
	row := publicationConstant(s, nodes[2])
	require.NoError(t, g.ReplaceConstantValuesContext(t.Context(), s.ScopeID, "main.go", []graph_store.ConstantValueRow{row}))
	clone, err := g.CloneContext(t.Context())
	require.NoError(t, err)
	n, e, err := clone.RemoveNodesByIDContext(t.Context(), []string{"", "missing", nodes[0].ID, nodes[0].ID, nodes[2].ID})
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Equal(t, 1, e)
	require.Equal(t, nodes[1:2], clone.allNodes())
	require.Empty(t, clone.allEdges())
	facts, err := clone.SidecarSnapshotContext(t.Context())
	require.NoError(t, err)
	require.Empty(t, facts.ConstantValues)
	require.Len(t, g.allNodes(), 3)
	require.Len(t, g.allEdges(), 1)
	for _, ids := range [][]string{nil, {"", "missing"}} {
		n, e, err = clone.RemoveNodesByIDContext(t.Context(), ids)
		require.NoError(t, err)
		require.Zero(t, n)
		require.Zero(t, e)
	}
	_, _, err = clone.RemoveNodesByIDContext(nil, []string{nodes[1].ID})
	require.ErrorIs(t, err, graph_store.ErrNilContext)
}
