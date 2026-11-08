package fullvalueflow_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/fullvalueflow"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveOwnedCallables retains actual nested closure dependencies without collecting sibling storage.
func TestResolveOwnedCallables(t *testing.T) {
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction}, {ID: "factory", Kind: basetypes.KindFunction},
		{ID: "closure", Kind: basetypes.KindClosure}, {ID: "local", Kind: basetypes.KindLocal},
	}, []*basetypes.Edge{
		{From: "root", To: "factory", Kind: basetypes.EdgeCalls},
		{From: "closure", To: "factory", Kind: basetypes.EdgeMemberOf},
		{From: "local", To: "factory", Kind: basetypes.EdgeMemberOf},
	}))
	result, err := fullvalueflow.Resolve(t.Context(), reader, []string{"root"}, querypolicy.Budget{MaxDepth: 3})
	require.NoError(t, err)
	require.False(t, result.Truncation.Truncated)
	var ids []string
	for _, candidate := range result.Candidates {
		ids = append(ids, candidate.Node.ID)
	}
	require.Equal(t, []string{"closure", "factory"}, ids)
}

// TestResolveDependencies follows bounded nested calls and terminates recursive cycles.
func TestResolveDependencies(t *testing.T) {
	ctx := t.Context()
	reader := graph_memory.New()
	nodes := []*basetypes.Node{{ID: "root", Kind: basetypes.KindFunction}, {ID: "middle", Kind: basetypes.KindFunction}, {ID: "leaf", Kind: basetypes.KindFunction}}
	edges := []*basetypes.Edge{{From: "root", To: "middle", Kind: basetypes.EdgeCalls}, {From: "middle", To: "leaf", Kind: basetypes.EdgeCalls}, {From: "leaf", To: "middle", Kind: basetypes.EdgeCalls}}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, edges))
	result, err := fullvalueflow.Resolve(ctx, reader, []string{"root"}, querypolicy.Budget{MaxDepth: 3, MaxCandidates: 8, MaxEdges: 12})
	require.NoError(t, err)
	var ids []string
	for _, candidate := range result.Candidates {
		ids = append(ids, candidate.Node.ID)
	}
	require.Equal(t, []string{"leaf", "middle"}, ids)
	require.False(t, result.Truncation.Truncated)
	limited, err := fullvalueflow.Resolve(ctx, reader, []string{"root"}, querypolicy.Budget{MaxDepth: 3, MaxCandidates: 8, MaxEdges: 2})
	require.NoError(t, err)
	require.True(t, limited.Truncation.Truncated)
	require.Equal(t, 2, limited.Truncation.ScannedEdges)
}

// TestResolvePrefersCommonDirectCallers avoids expanding unrelated neighborhoods
// when one callable directly owns all requested endpoints.
func TestResolvePrefersCommonDirectCallers(t *testing.T) {
	reader := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction},
		{ID: "sink", Kind: basetypes.KindFunction},
		{ID: "handler", Kind: basetypes.KindFunction, FilePath: "handler.go"},
		{ID: "source_only", Kind: basetypes.KindFunction, FilePath: "source.go"},
		{ID: "sink_only", Kind: basetypes.KindFunction, FilePath: "sink.go"},
		{ID: "unrelated", Kind: basetypes.KindFunction, FilePath: "unrelated.go"},
	}
	edges := []*basetypes.Edge{
		{From: "handler", To: "source", Kind: basetypes.EdgeCalls},
		{From: "handler", To: "sink", Kind: basetypes.EdgeCalls},
		{From: "source_only", To: "source", Kind: basetypes.EdgeCalls},
		{From: "sink_only", To: "sink", Kind: basetypes.EdgeCalls},
		{From: "handler", To: "unrelated", Kind: basetypes.EdgeCalls},
	}
	require.NoError(t, reader.AddBatchContext(t.Context(), nodes, edges))

	result, err := fullvalueflow.Resolve(t.Context(), reader, []string{"source", "sink"}, querypolicy.Budget{MaxDepth: 1, MaxCandidates: 8, MaxEdges: 32})
	require.NoError(t, err)
	require.False(t, result.Truncation.Truncated)
	require.Len(t, result.Candidates, 1)
	require.Equal(t, "handler", result.Candidates[0].Node.ID)
}

// TestResolveNodeAndFanoutBudgets preserves partial results with precise diagnostics.
func TestResolveNodeAndFanoutBudgets(t *testing.T) {
	for _, tc := range []struct {
		name   string
		budget querypolicy.Budget
		reason string
		nodes  int
	}{
		{name: "node limit", budget: querypolicy.Budget{MaxNodes: 2}, reason: graphquery.TruncationMaxNodes, nodes: 2},
		{name: "fanout limit", budget: querypolicy.Budget{MaxFanout: 1}, reason: graphquery.TruncationMaxFanout, nodes: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := graph_memory.New()
			require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{
				{ID: "root", Kind: basetypes.KindFunction},
				{ID: "a", Kind: basetypes.KindFunction},
				{ID: "b", Kind: basetypes.KindFunction},
			}, []*basetypes.Edge{
				{From: "root", To: "a", Kind: basetypes.EdgeCalls},
				{From: "root", To: "b", Kind: basetypes.EdgeCalls},
			}))
			result, err := fullvalueflow.Resolve(t.Context(), reader, []string{"root"}, tc.budget)
			require.NoError(t, err)
			require.True(t, result.Truncation.Truncated)
			require.Equal(t, []string{tc.reason}, result.Truncation.Reasons)
			require.Equal(t, tc.nodes, result.Truncation.ScannedNodes)
			require.Len(t, result.Candidates, 1)
			require.Equal(t, "a", result.Candidates[0].Node.ID)
		})
	}
}

// TestResolveDepthBoundary distinguishes a closed leaf from an unexpanded dependency.
func TestResolveDepthBoundary(t *testing.T) {
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction}, {ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction},
	}, []*basetypes.Edge{{From: "root", To: "a", Kind: basetypes.EdgeCalls}, {From: "a", To: "b", Kind: basetypes.EdgeCalls}}))
	for _, depth := range []int{1, 2} {
		result, err := fullvalueflow.Resolve(t.Context(), reader, []string{"root", "root"}, querypolicy.Budget{MaxDepth: depth})
		require.NoError(t, err)
		if depth == 1 {
			require.Equal(t, []string{graphquery.TruncationMaxDepth}, result.Truncation.Reasons)
			require.True(t, result.Truncation.Truncated)
			require.Len(t, result.Candidates, 1)
			continue
		}
		require.False(t, result.Truncation.Truncated)
		require.Len(t, result.Candidates, 2)
	}
}

// TestResolveSeedBudget counts unique seeds before issuing the bounded lookup.
func TestResolveSeedBudget(t *testing.T) {
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction}}, nil))
	for _, tc := range []struct {
		name      string
		seeds     []string
		truncated bool
	}{
		{name: "duplicates", seeds: []string{"", "a", "a"}},
		{name: "overflow", seeds: []string{"a", "b"}, truncated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := fullvalueflow.Resolve(t.Context(), reader, tc.seeds, querypolicy.Budget{MaxNodes: 1})
			require.NoError(t, err)
			require.Equal(t, tc.truncated, result.Truncation.Truncated)
			require.Equal(t, 1, result.Truncation.ScannedNodes)
			if tc.truncated {
				require.Equal(t, []string{graphquery.TruncationMaxNodes}, result.Truncation.Reasons)
			}
		})
	}
}

// TestResolve verifies scoring, scope filtering, ordering, and bounds.
func TestResolve(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "endpoint", Kind: basetypes.KindContract, WorkspaceID: "w", ProjectID: "p", RepoPrefix: "r", ScopeID: "s", Language: basetypes.LanguageGo},
		{ID: "provider", Kind: basetypes.KindFunction, FilePath: "a.go", WorkspaceID: "w", ProjectID: "p", RepoPrefix: "r", ScopeID: "s", Language: basetypes.LanguageGo},
		{ID: "caller", Kind: basetypes.KindMethod, FilePath: "b.go", WorkspaceID: "w", ProjectID: "p", RepoPrefix: "r", ScopeID: "s", Language: basetypes.LanguageGo},
		{ID: "foreign", Kind: basetypes.KindFunction, WorkspaceID: "other", RepoPrefix: "r", ProjectID: "p", Language: basetypes.LanguageGo},
		{ID: "foreign-language", Kind: basetypes.KindFunction, WorkspaceID: "w", ProjectID: "p", RepoPrefix: "r", ScopeID: "s", Language: basetypes.LanguageRust},
	}
	edges := []*basetypes.Edge{
		{From: "provider", To: "endpoint", Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved},
		{From: "endpoint", To: "caller", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "endpoint", To: "foreign", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "endpoint", To: "foreign-language", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	}
	identities := make(map[string]string)
	for _, node := range nodes {
		original := node.ID
		identity, err := scope.BuildScopeID(node.WorkspaceID, node.RepoPrefix, node.ProjectID)
		require.NoError(t, err)
		node.ScopeID = identity
		node.Name = original
		node.InitNodeID()
		identities[original] = node.ID
	}
	for _, edge := range edges {
		edge.From, edge.To = identities[edge.From], identities[edge.To]
	}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, edges))
	result, err := fullvalueflow.Resolve(ctx, reader, []string{identities["endpoint"]}, querypolicy.Budget{MaxCandidates: 1, MaxEdges: 10})
	require.NoError(t, err)
	require.Len(t, result.Candidates, 1)
	require.Equal(t, identities["provider"], result.Candidates[0].Node.ID)
	require.Equal(t, basetypes.EdgeProvides, result.Candidates[0].Reason)
	require.Equal(t, []string{"provides:" + basetypes.OriginASTResolved}, result.Candidates[0].Evidence)
	require.True(t, result.Truncation.Truncated)
	require.Equal(t, []string{graphquery.TruncationMaxCandidates}, result.Truncation.Reasons)
}

// TestResolveEmptyAndCancelled verifies empty and cancelled requests.
func TestResolveEmptyAndCancelled(t *testing.T) {
	reader := graph_memory.New()
	result, err := fullvalueflow.Resolve(context.Background(), reader, nil, querypolicy.Budget{})
	require.NoError(t, err)
	require.Empty(t, result.Candidates)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = fullvalueflow.Resolve(ctx, reader, nil, querypolicy.Budget{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = fullvalueflow.Resolve(nil, reader, nil, querypolicy.Budget{})
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	_, err = fullvalueflow.Resolve(context.Background(), nil, nil, querypolicy.Budget{})
	require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
}

// TestResolveEnforcesGlobalEdgeBudget verifies endpoints share one edge budget.
func TestResolveEnforcesGlobalEdgeBudget(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "one", Kind: basetypes.KindContract}, {ID: "two", Kind: basetypes.KindContract},
		{ID: "first", Kind: basetypes.KindFunction}, {ID: "second", Kind: basetypes.KindFunction},
	}
	edges := []*basetypes.Edge{
		{From: "first", To: "one", Kind: basetypes.EdgeProvides},
		{From: "second", To: "two", Kind: basetypes.EdgeProvides},
	}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, edges))
	result, err := fullvalueflow.Resolve(ctx, reader, []string{"one", "two"}, querypolicy.Budget{MaxCandidates: 10, MaxEdges: 1})
	require.NoError(t, err)
	require.Equal(t, 1, result.Truncation.ScannedEdges)
	require.Equal(t, []string{graphquery.TruncationMaxEdges}, result.Truncation.Reasons)
	require.Equal(t, "first", result.Candidates[0].Node.ID)
}
