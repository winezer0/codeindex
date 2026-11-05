package dataflow

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/valueflow"
)

// TestConservativeCalls checks exact invocation, slot, scope, feature gating and serialized diagnostics.
func TestConservativeCalls(t *testing.T) {
	for _, name := range []string{"opaque", "base", "other call", "other owner", "other scope", "other callee", "local body", "local closure", "cancelled", "budget", "limit error"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			scopeID, err := scope.BuildScopeID("test", "app", ".")
			require.NoError(t, err)
			ids := map[string]string{}
			for _, label := range []string{"owner", "input", "output", "error"} {
				node := &basetypes.Node{Name: label, Kind: basetypes.KindLocal, Language: basetypes.LanguageGo, FilePath: "flow.go",
					ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", UnitID: "app", StartLine: 1, StartCol: 1,
					Meta: map[string]any{basetypes.MetaConservativeValueFlow: name != "base"}}
				if label == "owner" {
					node.Kind = basetypes.KindFunction
				}
				if label == "input" && name == "other scope" {
					node.ScopeID, err = scope.BuildScopeID("foreign", "app", ".")
					require.NoError(t, err)
					node.WorkspaceID = "foreign"
				}
				node.InitNodeID()
				ids[label] = node.ID
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "opaque", PkgName: "example/opaque", Language: basetypes.LanguageGo, ScopeID: scopeID}.ToNodeID()
			if name == "local body" || name == "local closure" {
				node := &basetypes.Node{Name: "opaque", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, ScopeID: scopeID,
					WorkspaceID: "test", RepoPrefix: "app", ProjectID: ".", UnitID: "app", ModuleClass: basetypes.ModuleLocalProject}
				if name == "local closure" {
					node.Kind, node.ModuleClass = basetypes.KindClosure, basetypes.ModuleUnknown
					node.FilePath, node.StartLine = "flow.go", 1
				}
				node.InitNodeID()
				target = node.ID
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			call := &basetypes.Edge{From: ids["owner"], To: target, Kind: basetypes.EdgeCalls, SourceFile: "flow.go", Line: 3, SourceCol: 5,
				Meta: map[string]any{basetypes.MetaCallerCallable: ids["owner"], basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence"}}
			if name == "local closure" {
				call.ResolutionState = basetypes.ResolutionResolved
			}
			argument := graph_store.CloneEdge(call)
			argument.From, argument.Kind = ids["input"], basetypes.EdgeArgOf
			argument.Meta[basetypes.MetaArgIndex] = 1
			switch name {
			case "other call":
				argument.Meta[basetypes.MetaCallSiteID] = "different"
			case "other owner":
				argument.Meta[basetypes.MetaCallerCallable] = "different"
			}
			require.NoError(t, graph.AddEdgeContext(t.Context(), call))
			require.NoError(t, graph.AddEdgeContext(t.Context(), argument))
			for position, label := range []string{"output", "error"} {
				result := graph_store.CloneEdge(call)
				result.From, result.To, result.Kind = ids["owner"], ids[label], basetypes.EdgeReturnsTo
				if name == "other callee" {
					result.From = ids["input"]
				}
				result.Meta[basetypes.MetaReturnPosition] = position
				require.NoError(t, graph.AddEdgeContext(t.Context(), result))
			}
			ctx := t.Context()
			if name == "cancelled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			var limits LocationLimitResolver
			if name == "budget" {
				limits = func(string) (valueflow.Limits, error) { return valueflow.Limits{MaxStates: 1}, nil }
			}
			if name == "limit error" {
				limits = func(string) (valueflow.Limits, error) { return valueflow.Limits{MaxStates: -1}, nil }
			}
			err = materializeConservativeCalls(ctx, graph, limits)
			if name == "cancelled" {
				require.ErrorIs(t, err, context.Canceled)
				return
			}
			if name == "budget" {
				require.EqualError(t, err, basetypes.GapValueBindingBudget)
				return
			}
			if name == "limit error" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			sequence, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
			require.NoError(t, err)
			var observed []*basetypes.Edge
			for edge := range sequence {
				observed = append(observed, edge)
			}
			if name != "opaque" {
				require.Empty(t, observed)
				return
			}
			require.Len(t, observed, 2)
			for _, edge := range observed {
				require.Equal(t, ids["input"], edge.From)
				require.Equal(t, basetypes.ValueAssumptionOpaqueCall, edge.Meta[basetypes.MetaValueAssumption])
				require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
			}
			owner, err := graph_store.ReadNodeStrict(t.Context(), graph, ids["owner"])
			require.NoError(t, err)
			encoded, err := json.Marshal(owner)
			require.NoError(t, err)
			var restored basetypes.Node
			require.NoError(t, json.Unmarshal(encoded, &restored))
			diagnostics, err := basetypes.ValueFlowDiagnostics(&restored)
			require.NoError(t, err)
			require.Len(t, diagnostics, 2)
			require.Equal(t, basetypes.GapOpaqueValueFlow, diagnostics[0].Code)
			require.NoError(t, materializeConservativeCalls(t.Context(), graph, nil))
		})
	}
}

func TestAsyncLifecycleOwnsConservativeResult(t *testing.T) {
	fiber := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "fiber", PkgName: "builtins", Language: basetypes.LanguagePHP, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}
	method := func(name string) string {
		return basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: name, PkgName: "builtins", TypeName: "fiber", Language: basetypes.LanguagePHP, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}.ToNodeID()
	}
	tests := []struct {
		name   string
		call   *basetypes.Edge
		result *basetypes.Edge
		want   bool
	}{
		{name: "deferred constructor callback", call: &basetypes.Edge{To: fiber.ToNodeID()}, result: &basetypes.Edge{Meta: map[string]any{basetypes.MetaAsyncCallbackTarget: "closure"}}, want: true},
		{name: "receiver activation", call: &basetypes.Edge{To: method("start")}, result: &basetypes.Edge{}, want: true},
		{name: "final callback return", call: &basetypes.Edge{To: method("getReturn")}, result: &basetypes.Edge{}, want: true},
		{name: "unmodeled call", call: &basetypes.Edge{To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "lookup", PkgName: "builtins", TypeName: "fiber", Language: basetypes.LanguagePHP, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}.ToNodeID()}, result: &basetypes.Edge{}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, asyncLifecycleOwnsResult(test.call, test.result))
		})
	}
}
