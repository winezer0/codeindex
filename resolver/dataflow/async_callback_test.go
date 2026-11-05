package dataflow

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestAsyncCallbackContracts excludes unresolved and user-defined scheduler lookalikes.
func TestAsyncCallbackContracts(t *testing.T) {
	for _, target := range []basetypes.ToNode{
		{Language: basetypes.LanguageJava, PkgName: "java.util.concurrent", TypeName: "CompletableFuture", NodeKind: basetypes.KindMethod, Name: "supplyAsync"},
		{Language: basetypes.LanguageCSharp, PkgName: "System.Threading.Tasks", TypeName: "Task", NodeKind: basetypes.KindMethod, Name: "Run"},
		{Language: basetypes.LanguageCpp, PkgName: "future", NodeKind: basetypes.KindFunction, Name: "async"},
		{Language: basetypes.LanguageRust, PkgName: "std::thread", NodeKind: basetypes.KindFunction, Name: "spawn"},
	} {
		target.IsResolved, target.SystemLayer = true, basetypes.SystemLayerStdlib
		require.Equal(t, 1, asyncCallbackArgument(target))
		target.IsResolved = false
		require.Zero(t, asyncCallbackArgument(target))
		target.IsResolved, target.SystemLayer = true, basetypes.SystemLayerNone
		require.Zero(t, asyncCallbackArgument(target))
	}
}

// TestAsyncCallbackInvocation preserves captured context and rejects foreign result ownership.
func TestAsyncCallbackInvocation(t *testing.T) {
	for _, foreign := range []bool{false, true} {
		graph := graph_memory.New()
		scopeID, err := scope.BuildScopeID("workspace", "app", ".")
		require.NoError(t, err)
		ids := map[string]string{}
		for _, name := range []string{"owner", "callback", "result", "input"} {
			node := &basetypes.Node{Kind: basetypes.KindLocal, Name: name, Language: basetypes.LanguageJava,
				ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "app", ProjectID: ".", UnitID: "app", FilePath: "Flow.java", StartLine: 1, StartCol: 1}
			if name == "callback" {
				node.Kind = basetypes.KindClosure
			}
			if name == "owner" {
				node.Kind = basetypes.KindFunction
			}
			if name == "result" && foreign {
				node.Language = basetypes.LanguagePython
			}
			ids[name] = node.InitNodeID()
			require.NoError(t, graph.AddNodeContext(t.Context(), node))
		}
		for _, name := range []string{"callback", "input"} {
			require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{Kind: basetypes.EdgeMemberOf, From: ids[name], To: ids["owner"]}))
		}
		require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: ids["input"], To: ids["callback"], Meta: map[string]any{basetypes.MetaReturnPosition: 0}}))
		result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "scheduler", To: ids["result"], SourceFile: "Flow.java", Line: 2, SourceCol: 5,
			Meta: map[string]any{basetypes.MetaCallerCallable: ids["owner"], basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence", basetypes.MetaReturnsToCall: true}}
		admitted, err := addAsyncCallbackInvocation(t.Context(), graph, result, ids["callback"])
		require.NoError(t, err)
		require.Equal(t, !foreign, admitted)
		edges, err := graph_store.ReadOutEdgesStrict(t.Context(), graph, ids["callback"])
		require.NoError(t, err)
		var observed []*basetypes.Edge
		for _, edge := range edges {
			if edge.Kind == basetypes.EdgeReturnsTo {
				observed = append(observed, edge)
			}
		}
		if foreign {
			require.Empty(t, observed)
			continue
		}
		require.Len(t, observed, 1)
		require.Equal(t, ids["result"], observed[0].To)
		require.Equal(t, true, observed[0].Meta[basetypes.MetaAsyncCallbackInvocation])
		require.Equal(t, basetypes.ValueAssumptionAsync, observed[0].Meta[basetypes.MetaValueAssumption])
		require.NoError(t, rewriteReturnsTo(t.Context(), graph, observed[0]))
		require.Equal(t, ids["callback"], observed[0].From)
	}
}
