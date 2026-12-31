package dataflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

// TestAsyncPayloadContracts checks exact catalog identities and rejects user-defined lookalikes.
func TestAsyncPayloadContracts(t *testing.T) {
	for _, target := range []basetypes.ToNode{
		builtin.MakeToNodeWithKind(basetypes.LanguageJavaScript, "Promise.resolve", basetypes.KindMethod),
		builtin.MakeToNodeWithKind(basetypes.LanguageTypeScript, "Promise.resolve", basetypes.KindMethod),
		{NodeKind: basetypes.KindFunction, Name: "create_task", PkgName: "asyncio", Language: basetypes.LanguagePython, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true},
		{NodeKind: basetypes.KindMethod, Name: "FromResult", Method: "FromResult", TypeName: "Task", PkgName: "System.Threading.Tasks", Language: basetypes.LanguageCSharp, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true},
	} {
		t.Run(target.Language, func(t *testing.T) {
			require.Equal(t, 1, asyncPayloadArgument(target))
			target.IsResolved = false
			require.Zero(t, asyncPayloadArgument(target))
			target.IsResolved, target.SystemLayer = true, ""
			require.Zero(t, asyncPayloadArgument(target))
		})
	}
}

// TestAsyncPayloadMaterialization checks actual call identity, scope isolation and configured limits.
func TestAsyncPayloadMaterialization(t *testing.T) {
	for _, name := range []string{"same", "native callee", "missing native callee", "other call", "other owner", "other scope", "other language", "other position", "missing value", "budget", "invalid policy", "policy error", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			ids := map[string]string{}
			scopeID, scopeErr := scope.BuildScopeID("test", "app", ".")
			require.NoError(t, scopeErr)
			foreignScope, scopeErr := scope.BuildScopeID("other", "app", ".")
			require.NoError(t, scopeErr)
			for _, id := range []string{"caller", "input", "task", "task2"} {
				node := &basetypes.Node{Name: id, Kind: basetypes.KindLocal, ScopeID: scopeID, Language: basetypes.LanguageJavaScript, FilePath: "flow.js", StartLine: 1, StartCol: 1, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", UnitID: "app"}
				if id == "input" && name == "other scope" {
					node.ScopeID, node.WorkspaceID = foreignScope, "other"
				}
				if id == "input" && name == "other language" {
					node.Language = basetypes.LanguagePython
				}
				node.InitNodeID()
				ids[id] = node.ID
				if id != "input" || name != "missing value" {
					require.NoError(t, graph.AddNodeContext(t.Context(), node))
				}
			}
			callee := builtin.MakeToNodeWithKind(basetypes.LanguageJavaScript, "Promise.resolve", basetypes.KindMethod)
			target := callee.InitToNodeID()
			if name == "native callee" || name == "missing native callee" {
				node := &basetypes.Node{Name: callee.Name, Kind: callee.NodeKind, Language: callee.Language, TypeName: callee.TypeName,
					SystemLayer: callee.SystemLayer, ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: "."}
				node.ID = node.IdentityTarget().NativeNodeID()
				target = node.ID
				if name == "native callee" {
					require.NoError(t, graph.AddNodeContext(t.Context(), node))
				}
			}
			meta := map[string]any{basetypes.MetaCallerCallable: ids["caller"], basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence", basetypes.MetaArgIndex: 1}
			argument := &basetypes.Edge{From: ids["input"], To: target, Kind: basetypes.EdgeArgOf, SourceFile: "flow.js", Line: 2, SourceCol: 4, Meta: meta}
			result := &basetypes.Edge{From: target, To: ids["task"], Kind: basetypes.EdgeReturnsTo, SourceFile: "flow.js", Line: 2, SourceCol: 4, Meta: graph_store.CloneEdge(argument).Meta}
			arguments := []*basetypes.Edge{argument}
			results := []*basetypes.Edge{result}
			var limits AsyncLimitResolver
			ctx := t.Context()
			sentinel := errors.New("policy unavailable")
			switch name {
			case "other call":
				argument.Meta[basetypes.MetaCallSiteID] = "different"
			case "other owner":
				argument.Meta[basetypes.MetaCallerCallable] = "different"
			case "other position":
				argument.Meta[basetypes.MetaArgIndex] = 2
			case "budget":
				nextArgument := graph_store.CloneEdge(argument)
				nextArgument.Line = 3
				nextArgument.Meta[basetypes.MetaCallSiteID] = "site2"
				nextArgument.Meta[basetypes.MetaOccurrenceID] = "occurrence2"
				nextResult := graph_store.CloneEdge(nextArgument)
				nextResult.From, nextResult.To, nextResult.Kind = target, ids["task2"], basetypes.EdgeReturnsTo
				arguments = append(arguments, nextArgument)
				results = append(results, nextResult)
				limits = func(string) (int, error) { return 1, nil }
			case "invalid policy":
				limits = func(string) (int, error) { return -1, nil }
			case "policy error":
				limits = func(string) (int, error) { return 0, sentinel }
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			err := materializeAsyncPayloads(ctx, graph, results, arguments, limits, nil)
			switch name {
			case "budget":
				require.EqualError(t, err, basetypes.GapValueBindingBudget)
			case "invalid policy":
				require.EqualError(t, err, invalidAsyncLimitMessage)
			case "policy error":
				require.ErrorIs(t, err, sentinel)
			case "cancelled":
				require.ErrorIs(t, err, context.Canceled)
			default:
				require.NoError(t, err)
			}
			edges, readErr := graph_store.ReadOutEdgesStrict(t.Context(), graph, ids["input"])
			require.NoError(t, readErr)
			if name == "same" || name == "native callee" || name == "budget" {
				require.Len(t, edges, 1)
				require.Equal(t, ids["task"], edges[0].To)
				require.Equal(t, basetypes.ValueProofCandidate, edges[0].Meta[basetypes.MetaValueProof])
				require.Equal(t, basetypes.ValueAssumptionAsync, edges[0].Meta[basetypes.MetaValueAssumption])
			} else {
				require.Empty(t, edges)
			}
		})
	}
}
