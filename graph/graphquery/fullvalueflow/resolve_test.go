package fullvalueflow_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/fullvalueflow"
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
	result, err := fullvalueflow.Resolve(ctx, reader, []string{"endpoint"}, fullvalueflow.Budget{MaxCandidates: 1, MaxTraversalEdges: 10})
	require.NoError(t, err)
	require.Len(t, result, 1)
	require.Equal(t, "provider", result[0].Node.ID)
	require.Equal(t, basetypes.EdgeProvides, result[0].Reason)
	require.Equal(t, []string{"provides:" + basetypes.OriginASTResolved}, result[0].Evidence)
}

// TestResolveEmptyAndCancelled verifies empty and cancelled requests.
func TestResolveEmptyAndCancelled(t *testing.T) {
	reader := graph_memory.New()
	result, err := fullvalueflow.Resolve(context.Background(), reader, nil, fullvalueflow.Budget{})
	require.NoError(t, err)
	require.Empty(t, result)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = fullvalueflow.Resolve(ctx, reader, nil, fullvalueflow.Budget{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = fullvalueflow.Resolve(nil, reader, nil, fullvalueflow.Budget{})
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	_, err = fullvalueflow.Resolve(context.Background(), nil, nil, fullvalueflow.Budget{})
	require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
}
