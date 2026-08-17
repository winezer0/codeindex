package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/semantic/goanalysis"
	"go.uber.org/zap"
)

// TestGoAnalysisGraphQueryInterfaceDispatch verifies that go/types enrichment
// supplies implicit implementation edges consumed by graphquery.
func TestGoAnalysisGraphQueryInterfaceDispatch(t *testing.T) {
	fixture := crossFileFixturePath(t)
	idx, graph := NewIndexerForTest(t, DefaultConfig())
	defer idx.Close()

	_, err := idx.IndexCtx(t.Context(), fixture)
	require.NoError(t, err)

	provider := goanalysis.NewProvider(false, zap.NewNop())
	result, err := provider.Enrich(graph, fixture)
	require.NoError(t, err)
	require.NotNil(t, result)

	runner := graph.GetNodeByQualName("services.Runner")
	shellRunner := graph.GetNodeByQualName("services.ShellRunner")
	runWithInterface := graph.GetNodeByQualName("services.RunWithInterface")
	shellRun := graph.GetNodeByQualName("services.ShellRunner.Run")
	require.NotNil(t, runner)
	require.NotNil(t, shellRunner)
	require.NotNil(t, runWithInterface)
	require.NotNil(t, shellRun)

	require.True(t, hasExactEdge(graph, shellRunner.ID, runner.ID, basetypes.EdgeImplements),
		"goanalysis should add the implicit ShellRunner -> Runner edge")

	engine, err := graphquery.NewContextQueryEngineWithContext(t.Context(), graph)
	require.NoError(t, err)
	interfaceRun := findInterfaceMethod(graph)
	require.NotEmpty(t, interfaceRun)
	query := engine.QueryBetween(t.Context(), []string{runWithInterface.ID}, []string{shellRun.ID}, graphquery.Policy{
		AllowedKinds:    []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeOverrides},
		IncludeDispatch: true,
	})
	require.NotEmpty(t, query.Paths)
	require.Equal(t, []string{runWithInterface.ID, interfaceRun, shellRun.ID}, query.Paths[0].Nodes)

	command := findNode(graph, basetypes.KindFunction, "Command", "os/exec")
	require.NotNil(t, command)
	chain := engine.QueryBetween(t.Context(), []string{runWithInterface.ID}, []string{command.ID}, graphquery.Policy{
		AllowedKinds:    []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeOverrides},
		IncludeDispatch: true,
	})
	require.NotEmpty(t, chain.Paths)
	require.Equal(t, []string{runWithInterface.ID, interfaceRun, shellRun.ID, command.ID}, chain.Paths[0].Nodes)
}

func findInterfaceMethod(graph interface {
	AllNodes() []*basetypes.Node
}) string {
	for _, node := range graph.AllNodes() {
		if node != nil && node.Kind == basetypes.KindMethod && node.Name == "Run" && node.TypeName == "Runner" {
			return node.ID
		}
	}
	return ""
}

func hasExactEdge(graph interface {
	GetOutEdges(string) []*basetypes.Edge
}, from, to string, kind basetypes.EdgeKind) bool {
	for _, edge := range graph.GetOutEdges(from) {
		if edge != nil && edge.To == to && edge.Kind == kind {
			return true
		}
	}
	return false
}

func findNode(graph interface {
	AllNodes() []*basetypes.Node
}, kind basetypes.NodeKind, name, pkgName string) *basetypes.Node {
	for _, node := range graph.AllNodes() {
		if node != nil && node.Kind == kind && node.Name == name && node.PkgName == pkgName {
			return node
		}
	}
	return nil
}
