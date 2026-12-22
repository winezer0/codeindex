//go:build goanalysis_integration

package indexer_test

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/semantic/goanalysis"
)

// TestGoAnalysisGraphQueryInterfaceDispatch checks exact declarations, same-line calls, and all known implementations.
func TestGoAnalysisGraphQueryInterfaceDispatch(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping semantic graph-query integration fixture in short mode")
	}
	fixture := crossFileFixturePath(t)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			config := DefaultConfig()
			config.EnableSemanticPhase = false
			instance, err := indexer.New(store, indexer.NewRegistryWithOptions(config.ParserOptions), config, nil)
			require.NoError(t, err)
			defer instance.Close()
			_, err = instance.IndexCtx(t.Context(), fixture)
			require.NoError(t, err)

			provider := goanalysis.NewProvider(false, nil)
			defer provider.Close()
			enrichGraph := func() {
				scoped, scopeErr := instance.ScopedGraph()
				require.NoError(t, scopeErr)
				result, enrichErr := provider.Enrich(t.Context(), scoped, fixture)
				require.NoError(t, enrichErr)
				require.NotNil(t, result)
			}
			enrichGraph()
			assertGoInterfaceDispatch(t, store)
			beforeReindex := interfaceRelationSnapshot(t, store)

			_, err = instance.ReindexFilesContext(t.Context(), fixture, []string{"internal/services/runner.go"})
			require.NoError(t, err)
			enrichGraph()
			require.Equal(t, beforeReindex, interfaceRelationSnapshot(t, store), "incremental reindex must preserve semantic method identities")

			require.NoError(t, instance.Close())
			store = reopen()
			require.Equal(t, beforeReindex, interfaceRelationSnapshot(t, store), "backend reopen must preserve semantic method identities")
			assertGoInterfaceDispatch(t, store)
		})
	}
}

// assertGoInterfaceDispatch checks call targets and query-time implementation projection.
func assertGoInterfaceDispatch(t *testing.T, graph graph_store.ContextReader) {
	t.Helper()
	runner := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.Runner")
	otherRunner := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.OtherRunner")
	shellRunner := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.ShellRunner")
	alternateRunner := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.AlternateRunner")
	runWithInterface := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.RunWithInterface")
	runPair := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.RunPair")
	runWithOther := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.RunWithOtherInterface")
	runWithConcrete := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.RunWithConcrete")
	shellRun := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.ShellRunner.Run")
	alternateRun := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.AlternateRunner.Run")
	require.NotNil(t, runner)
	require.NotNil(t, otherRunner)
	require.NotNil(t, shellRunner)
	require.NotNil(t, alternateRunner)
	require.NotNil(t, runWithInterface)
	require.NotNil(t, runPair)
	require.NotNil(t, runWithOther)
	require.NotNil(t, runWithConcrete)
	require.NotNil(t, shellRun)
	require.NotNil(t, alternateRun)

	interfaceRun := interfaceMethod(t, graph, runner.ID, "Run")
	otherInterfaceRun := interfaceMethod(t, graph, otherRunner.ID, "Run")
	require.True(t, hasExactEdge(t, graph, shellRunner.ID, runner.ID, basetypes.EdgeImplements))
	require.True(t, hasExactEdge(t, graph, alternateRunner.ID, runner.ID, basetypes.EdgeImplements))
	require.False(t, hasExactEdge(t, graph, shellRunner.ID, otherRunner.ID, basetypes.EdgeImplements))
	require.False(t, hasExactEdge(t, graph, alternateRunner.ID, otherRunner.ID, basetypes.EdgeImplements))
	require.True(t, hasExactEdge(t, graph, runWithInterface.ID, interfaceRun, basetypes.EdgeCalls))
	require.True(t, hasExactEdge(t, graph, runWithOther.ID, otherInterfaceRun, basetypes.EdgeCalls))
	if hasExactEdge(t, graph, runWithOther.ID, interfaceRun, basetypes.EdgeCalls) {
		t.Fatalf("same-named methods collapsed: runner=%s other=%s callTargets=%v", interfaceRun, otherInterfaceRun, callTargets(t, graph, runWithOther.ID))
	}
	require.True(t, hasExactEdge(t, graph, runWithConcrete.ID, shellRun.ID, basetypes.EdgeCalls), "direct concrete calls must remain resolved")

	pairCalls := exactCallEdges(t, graph, runPair.ID, interfaceRun)
	require.Len(t, pairCalls, 2, "both same-line calls must resolve to the declaration")
	require.Greater(t, pairCalls[0].SourceCol, 0)
	require.Greater(t, pairCalls[1].SourceCol, 0)
	require.NotEqual(t, pairCalls[0].SourceCol, pairCalls[1].SourceCol)
	require.Equal(t, pairCalls[0].Line, pairCalls[1].Line)

	engine, err := querycompose.NewEngine(t.Context(), graph)
	require.NoError(t, err)
	for _, implementation := range []*basetypes.Node{shellRun, alternateRun} {
		query, queryErr := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
			Starts: []string{runWithInterface.ID}, Targets: []string{implementation.ID}, Direction: querypolicy.DirectionBidirectional,
			Policy: querypolicy.Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo}, IncludeMethodDispatch: true},
		})
		require.NoError(t, queryErr)
		require.NotEmpty(t, query.Paths, implementation.QualName)
		require.Equal(t, []string{runWithInterface.ID, interfaceRun, implementation.ID}, query.Paths[0].Nodes)
	}
	command := findNode(graph, basetypes.KindFunction, "Command", "os/exec")
	require.NotNil(t, command)
	chain, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
		Starts: []string{runWithInterface.ID}, Targets: []string{command.ID}, Direction: querypolicy.DirectionBidirectional,
		Policy: querypolicy.Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo}, IncludeMethodDispatch: true},
	})
	require.NoError(t, err)
	require.NotEmpty(t, chain.Paths)
	require.Equal(t, []string{runWithInterface.ID, interfaceRun, shellRun.ID, command.ID}, chain.Paths[0].Nodes)
}

// interfaceMethod finds a method declaration by its exact owner and name.
func interfaceMethod(t *testing.T, graph graph_store.ContextReader, ownerID, name string) string {
	t.Helper()
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindMethod || node.Name != name {
			continue
		}
		if hasExactEdge(t, graph, node.ID, ownerID, basetypes.EdgeMemberOf) {
			return node.ID
		}
	}
	t.Fatalf("interface method %s.%s was not found", basetypes.ToNodeFromID(ownerID).Name, name)
	return ""
}

// callTargets lists direct call targets for failure diagnostics.
func callTargets(t *testing.T, graph graph_store.ContextReader, callerID string) []string {
	t.Helper()
	var targets []string
	for _, edge := range graph_testutil.OutEdgesNoT(t.Context(), graph, callerID) {
		if edge != nil && edge.Kind == basetypes.EdgeCalls {
			targets = append(targets, edge.To)
		}
	}
	return targets
}

// exactCallEdges returns call occurrences from one caller to one declaration.
func exactCallEdges(t *testing.T, graph graph_store.ContextReader, callerID, targetID string) []*basetypes.Edge {
	t.Helper()
	var matches []*basetypes.Edge
	for _, edge := range graph_testutil.OutEdgesNoT(t.Context(), graph, callerID) {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.To == targetID {
			matches = append(matches, edge)
		}
	}
	return matches
}

// interfaceRelationSnapshot returns deterministic facts relevant to the dispatch regression.
func interfaceRelationSnapshot(t *testing.T, graph graph_store.ContextReader) []string {
	t.Helper()
	wanted := map[string]bool{}
	for _, name := range []string{"RunWithInterface", "RunPair", "RunWithOtherInterface", "RunWithConcrete", "ShellRunner", "AlternateRunner"} {
		node := graph_testutil.NodeByQualName(t, t.Context(), graph, "services."+name)
		require.NotNil(t, node)
		wanted[node.ID] = true
	}
	var snapshot []string
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && wanted[edge.From] && (edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeImplements) {
			snapshot = append(snapshot, basetypes.StableEdgeSignature(edge))
		}
	}
	sort.Strings(snapshot)
	return snapshot
}

// hasExactEdge checks one directed relation without collapsing call occurrences.
func hasExactEdge(t *testing.T, graph graph_store.ContextReader, from, to string, kind basetypes.EdgeKind) bool {
	t.Helper()
	for _, edge := range graph_testutil.OutEdgesNoT(t.Context(), graph, from) {
		if edge != nil && edge.To == to && edge.Kind == kind {
			return true
		}
	}
	return false
}
