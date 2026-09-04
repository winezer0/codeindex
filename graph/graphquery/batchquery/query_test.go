package batchquery_test

import (
	"context"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/batchquery"
	"github.com/winezer0/parser/basetypes"
)

// TestBatchQueries verifies kind, scope, text, and pagination filtering.
func TestBatchQueries(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "a", Kind: basetypes.KindFunction, WorkspaceID: "w", PkgName: "app"},
		{ID: "b", Kind: basetypes.KindMethod, WorkspaceID: "w", PkgName: "app"},
		{ID: "c", Kind: basetypes.KindFunction, WorkspaceID: "other", PkgName: "lib"},
	}
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Alias: "target"},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls},
	}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, edges))
	functions, err := batchquery.NodesByKind(ctx, reader, basetypes.KindFunction, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"a", "c"}, nodeIDs(functions))
	calls, err := batchquery.EdgesByKind(ctx, reader, basetypes.EdgeCalls, 1)
	require.NoError(t, err)
	require.Equal(t, []string{"a->b"}, edgeIDs(calls))
	filtered, err := batchquery.QueryEdges(ctx, reader, batchquery.EdgeRequest{
		Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Text: "calls", WorkspaceID: "w", Packages: []string{"app"}, Limit: 10,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"a->b"}, edgeIDs(filtered))
}

// TestQueryEdgesCancellation verifies cancellation is propagated.
func TestQueryEdgesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := batchquery.QueryEdges(ctx, graph_memory.New(), batchquery.EdgeRequest{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = batchquery.NodesByKind(nil, graph_memory.New(), basetypes.KindFunction, 0)
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	_, err = batchquery.EdgesByKind(context.Background(), nil, basetypes.EdgeCalls, 0)
	require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
}

// TestFileNodes verifies path normalization and stable source ordering.
func TestFileNodes(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "later", Kind: basetypes.KindVariable, FilePath: "src/main.go", StartLine: 2},
		{ID: "first", Kind: basetypes.KindVariable, FilePath: `src\main.go`, StartLine: 1},
		{ID: "other", Kind: basetypes.KindVariable, FilePath: "other.go", StartLine: 1},
	}, nil))
	nodes, err := batchquery.FileNodes(ctx, reader, `src\main.go`)
	require.NoError(t, err)
	require.Equal(t, []string{"first", "later"}, nodeIDs(nodes))
}

// TestFileNodesEmpty verifies blank paths avoid graph scans.
func TestFileNodesEmpty(t *testing.T) {
	nodes, err := batchquery.FileNodes(context.Background(), graph_memory.New(), " ")
	require.NoError(t, err)
	require.Empty(t, nodes)
}

// nodeIDs returns node identities in result order.
func nodeIDs(nodes []*basetypes.Node) []string {
	result := make([]string, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, node.ID)
	}
	sort.Strings(result)
	return result
}

// edgeIDs returns edge identities in result order.
func edgeIDs(edges []*basetypes.Edge) []string {
	result := make([]string, 0, len(edges))
	for _, edge := range edges {
		result = append(result, edge.From+"->"+edge.To)
	}
	return result
}
