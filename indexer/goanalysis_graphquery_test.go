//go:build goanalysis_integration

package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/semantic/goanalysis"
)

// TestGoAnalysisGraphQueryInterfaceDispatch verifies that go/types enrichment
// supplies implicit implementation edges consumed by graphquery.
func TestGoAnalysisGraphQueryInterfaceDispatch(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping semantic graph-query integration fixture in short mode")
	}
	fixture := crossFileFixturePath(t)
	idx, graph := NewIndexerForTest(t, DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), fixture)
	require.NoError(t, err)
	provider := goanalysis.NewProvider(false, nil)
	scopedGraph, err := idx.ScopedGraph()
	require.NoError(t, err)
	result, err := provider.Enrich(context.Background(), scopedGraph, fixture)
	require.NoError(t, err)
	require.NotNil(t, result)
	runner := graph_testutil.NodeByQualName(t, context.Background(), graph, "services.Runner")
	shellRunner := graph_testutil.NodeByQualName(t, context.Background(), graph, "services.ShellRunner")
	runWithInterface := graph_testutil.NodeByQualName(t, context.Background(), graph, "services.RunWithInterface")
	shellRun := graph_testutil.NodeByQualName(t, context.Background(), graph, "services.ShellRunner.Run")
	require.NotNil(t, runner)
	require.NotNil(t, shellRunner)
	require.NotNil(t, runWithInterface)
	require.NotNil(t, shellRun)
	require.True(t, hasExactEdge(graph, shellRunner.ID, runner.ID, basetypes.EdgeImplements),
		"goanalysis should add the implicit ShellRunner -> Runner edge")
	engine, err := querycompose.NewEngine(t.Context(), graph)
	require.NoError(t, err)
	interfaceRun := findInterfaceMethod(graph)
	require.NotEmpty(t, interfaceRun)
	query, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
		Starts: []string{runWithInterface.ID}, Targets: []string{shellRun.ID}, Direction: querypolicy.DirectionBidirectional,
		Policy: querypolicy.Policy{
			AllowedKinds:          []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo},
			IncludeMethodDispatch: true,
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, query.Paths)
	require.Equal(t, []string{runWithInterface.ID, interfaceRun, shellRun.ID}, query.Paths[0].Nodes)
	command := findNode(graph, basetypes.KindFunction, "Command", "os/exec")
	require.NotNil(t, command)
	chain, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
		Starts: []string{runWithInterface.ID}, Targets: []string{command.ID}, Direction: querypolicy.DirectionBidirectional,
		Policy: querypolicy.Policy{
			AllowedKinds:          []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo},
			IncludeMethodDispatch: true,
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, chain.Paths)
	require.Equal(t, []string{runWithInterface.ID, interfaceRun, shellRun.ID, command.ID}, chain.Paths[0].Nodes)
}
func findInterfaceMethod(graph graph_store.ContextReader) string {
	for _, node := range graph_testutil.AllNodesNoT(context.Background(), graph) {
		if node != nil && node.Kind == basetypes.KindMethod && node.Name == "Run" && node.TypeName == "Runner" {
			return node.ID
		}
	}
	return ""
}
func hasExactEdge(graph graph_store.ContextReader, from, to string, kind basetypes.EdgeKind) bool {
	for _, edge := range graph_testutil.OutEdgesNoT(context.Background(), graph, from) {
		if edge != nil && edge.To == to && edge.Kind == kind {
			return true
		}
	}
	return false
}
