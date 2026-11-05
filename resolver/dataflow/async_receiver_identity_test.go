package dataflow

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestAsyncReceiverRetainsActualResults preserves competing occurrences and never adds a verified return shortcut.
func TestAsyncReceiverRetainsActualResults(t *testing.T) {
	graph := graph_memory.New()
	scopeID, err := scope.BuildScopeID("test", "app", ".")
	require.NoError(t, err)
	ids := map[string]string{}
	for _, name := range []string{"owner", "future", "output"} {
		node := &basetypes.Node{Name: name, Kind: basetypes.KindLocal, ScopeID: scopeID, Language: basetypes.LanguageJava, FilePath: "Flow.java", StartLine: 1, StartCol: 1, WorkspaceID: "test", RepoPrefix: "app", ProjectID: "."}
		node.InitNodeID()
		require.NoError(t, graph.AddNodeContext(t.Context(), node))
		ids[name] = node.ID
	}
	library := &basetypes.Node{Kind: basetypes.KindMethod, Name: "join", TypeName: "CompletableFuture", PkgName: "java.util.concurrent", SystemLayer: basetypes.SystemLayerStdlib, ScopeID: scopeID, Language: basetypes.LanguageJava, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", ModuleClass: basetypes.ModuleStandardLibrary}
	library.InitNodeID()
	require.NoError(t, graph.AddNodeContext(t.Context(), library))
	target := library.ID
	var results []*basetypes.Edge
	for _, line := range []int{2, 3} {
		result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: target, To: ids["output"], SourceFile: "Flow.java", Line: line, SourceCol: 5,
			Meta: map[string]any{basetypes.MetaCallerCallable: ids["owner"], basetypes.MetaCallSiteID: fmt.Sprint("site", line), basetypes.MetaOccurrenceID: fmt.Sprint("occurrence", line), basetypes.MetaReturnsToCall: true, basetypes.MetaReturnPosition: 0, basetypes.MetaCallReceiverValues: []string{ids["future"]}}}
		require.NoError(t, graph.AddEdgeContext(t.Context(), result))
		results = append(results, result)
	}
	policy := asyncReceiverContext{counts: map[string]int{}}
	for _, result := range append(results, results[0]) {
		require.NoError(t, materializeAsyncReceiver(t.Context(), graph, result, policy))
	}
	observed := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		fact := basetypes.DataflowFactFromEdge(edge)
		require.Equal(t, basetypes.ValueProofCandidate, fact.ValueProof)
		require.Equal(t, basetypes.ValueAssumptionAsync, fact.ValueAssumption)
		require.True(t, fact.HasReturnIndex)
		require.Zero(t, fact.ReturnIndex)
		require.NotEmpty(t, fact.CallSiteID)
		require.NotEmpty(t, fact.OccurrenceID)
		observed[string(edge.Kind)]++
		if edge.Kind == basetypes.EdgeReturnsTo {
			require.True(t, fact.ReturnsToCall)
		} else {
			require.Equal(t, target, fact.CalleeTarget)
		}
	}
	require.Equal(t, map[string]int{string(basetypes.EdgeReturnsTo): 2, string(basetypes.EdgeValueFlow): 2}, observed)
}
