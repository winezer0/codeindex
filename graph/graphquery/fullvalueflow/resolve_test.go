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
	"github.com/winezer0/parser/basetypes"
)

// TestResolve verifies scoring, scope filtering, ordering, and bounds.
func TestResolve(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "endpoint", Kind: basetypes.KindContract, WorkspaceID: "w", ProjectID: "p", RepoPrefix: "r"},
		{ID: "provider", Kind: basetypes.KindFunction, FilePath: "a.go", WorkspaceID: "w", ProjectID: "p", RepoPrefix: "r"},
		{ID: "caller", Kind: basetypes.KindMethod, FilePath: "b.go", WorkspaceID: "w", ProjectID: "p", RepoPrefix: "r"},
		{ID: "foreign", Kind: basetypes.KindFunction, WorkspaceID: "other"},
	}
	edges := []*basetypes.Edge{
		{From: "provider", To: "endpoint", Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved},
		{From: "endpoint", To: "caller", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "endpoint", To: "foreign", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, edges))
	result, err := fullvalueflow.Resolve(ctx, reader, []string{"endpoint"}, querypolicy.Budget{MaxCandidates: 1, MaxEdges: 10})
	require.NoError(t, err)
	require.Len(t, result.Candidates, 1)
	require.Equal(t, "provider", result.Candidates[0].Node.ID)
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
