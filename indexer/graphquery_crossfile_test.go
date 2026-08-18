package indexer_test

import (
	"context"
	"slices"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// TestGraphQueryFindsIndexedCrossFileGoChain verifies query traversal over indexed Go edges.
func TestGraphQueryFindsIndexedCrossFileGoChain(t *testing.T) {
	idx, graph := NewIndexerForTest(t, DefaultConfig())
	defer idx.Close()

	_, err := idx.IndexCtx(t.Context(), crossFileFixturePath(t))
	require.NoError(t, err)

	start := graph_testutil.NodeByQualName(t, context.Background(), graph, "handlers.Handle")
	middle := graph_testutil.NodeByQualName(t, context.Background(), graph, "services.Execute")
	target := findNode(graph, basetypes.KindFunction, "Command", "os/exec")
	require.NotNil(t, start)
	require.NotNil(t, middle)
	require.NotNil(t, target)
	require.NotEqual(t, start.FilePath, middle.FilePath)
	require.NotEqual(t, middle.FilePath, target.FilePath)

	engine, err := graphquery.NewContextQueryEngineWithContext(t.Context(), graph)
	require.NoError(t, err)
	result, err := engine.QueryContext(
		t.Context(), graphquery.QueryRequest{
			Starts: []string{start.ID}, Targets: []string{target.ID}, Direction: graphquery.DirectionBidirectional,
			Policy: graphquery.Policy{
				AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
				MaxDepth:     4,
				ReturnMode:   graphquery.ReturnShortestPair,
			},
		},
	)
	require.NoError(t, err)

	require.False(t, result.Truncated)
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{start.ID, middle.ID, target.ID}, result.Paths[0].Nodes)
	require.Equal(t, []string{start.FilePath, middle.FilePath}, queryEdgeFiles(result.Paths[0].Edges))
}

// TestGraphQueryFindsIndexedCrossFileJavaChain verifies the same query contract for Java.
func TestGraphQueryFindsIndexedCrossFileJavaChain(t *testing.T) {
	idx, graph := NewIndexerForTest(t, DefaultConfig())
	defer idx.Close()

	_, err := idx.IndexCtx(t.Context(), crossFileFixturePath(t))
	require.NoError(t, err)

	start := graph_testutil.NodeByQualName(t, context.Background(), graph, "example.crossfile.controller.CommandController.handle")
	middle := graph_testutil.NodeByQualName(t, context.Background(), graph, "example.crossfile.service.CommandService.executeRuntime")
	target := findBuiltin(graph, "java.lang.Runtime", "Runtime.exec")
	require.NotNil(t, start)
	require.NotNil(t, middle)
	require.NotNil(t, target)
	require.NotEqual(t, start.FilePath, middle.FilePath)
	require.NotEqual(t, middle.FilePath, target.FilePath)

	engine, err := graphquery.NewContextQueryEngineWithContext(t.Context(), graph)
	require.NoError(t, err)
	result, err := engine.QueryContext(
		t.Context(), graphquery.QueryRequest{
			Starts: []string{start.ID}, Targets: []string{target.ID}, Direction: graphquery.DirectionBidirectional,
			Policy: graphquery.Policy{
				AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
				MaxDepth:     4,
				MaxPaths:     10,
				ReturnMode:   graphquery.ReturnTopPaths,
			},
		},
	)
	require.NoError(t, err)

	require.False(t, result.Truncated)
	path := findQueryPath(result.Paths, []string{start.ID, middle.ID, target.ID})
	require.NotNil(t, path)
	require.Equal(t, []string{start.FilePath, middle.FilePath}, queryEdgeFiles(path.Edges))
}

// queryEdgeFiles returns the source file of each persisted path edge.
func queryEdgeFiles(edges []*basetypes.Edge) []string {
	files := make([]string, 0, len(edges))
	for _, edge := range edges {
		if edge != nil {
			files = append(files, edge.SourceFile)
		}
	}
	return files
}

// findQueryPath returns the path with the requested ordered node IDs.
func findQueryPath(paths []graphquery.Path, nodes []string) *graphquery.Path {
	for index := range paths {
		if slices.Equal(paths[index].Nodes, nodes) {
			return &paths[index]
		}
	}
	return nil
}
