package dataflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type asyncLifecycleGraph struct {
	t     *testing.T
	graph *graph_memory.Graph
	ids   map[string]string
	scope string
}

// newAsyncLifecycleGraph supplies canonical values and real callable ownership for lifecycle tests.
func newAsyncLifecycleGraph(t *testing.T, language string) asyncLifecycleGraph {
	scopeID, err := scope.BuildScopeID("workspace", "app", ".")
	require.NoError(t, err)
	h := asyncLifecycleGraph{t: t, graph: graph_memory.New(), ids: map[string]string{}, scope: scopeID}
	for _, name := range []string{"owner", "callback", "parameter", "input", "handle", "other", "output"} {
		kind := basetypes.KindLocal
		if name == "owner" {
			kind = basetypes.KindFunction
		}
		if name == "callback" {
			kind = basetypes.KindClosure
		}
		if name == "parameter" {
			kind = basetypes.KindParam
		}
		node := &basetypes.Node{Kind: kind, Name: name, ScopeID: scopeID, Language: language,
			WorkspaceID: "workspace", RepoPrefix: "app", ProjectID: ".", UnitID: "app", FilePath: "flow", StartLine: 1, StartCol: 1,
			Meta: map[string]any{basetypes.MetaPosition: 1}}
		h.ids[name] = node.InitNodeID()
		require.NoError(t, h.graph.AddNodeContext(t.Context(), node))
	}
	h.add(&basetypes.Edge{Kind: basetypes.EdgeMemberOf, From: h.ids["callback"], To: h.ids["owner"]})
	h.add(&basetypes.Edge{Kind: basetypes.EdgeParamOf, From: h.ids["parameter"], To: h.ids["callback"]})
	h.add(&basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: h.ids["input"], To: h.ids["callback"], Meta: map[string]any{basetypes.MetaReturnPosition: 0}})
	return h
}

// add stores the original facts before the production coordinator rewrites them.
func (h asyncLifecycleGraph) add(edge *basetypes.Edge) {
	require.NoError(h.t, h.graph.AddEdgeContext(h.t.Context(), edge))
}

// invocation creates a distinct actual occurrence for a catalog target and its saved result.
func (h asyncLifecycleGraph) invocation(target basetypes.ToNode, site, output string, line int) (*basetypes.Edge, *basetypes.Edge) {
	target.IsResolved, target.SystemLayer = true, basetypes.SystemLayerStdlib
	library := &basetypes.Node{Kind: target.NodeKind, Name: target.Name, PkgName: target.PkgName, TypeName: target.TypeName,
		Language: target.Language, SystemLayer: target.SystemLayer, ModuleClass: basetypes.ModuleStandardLibrary,
		ScopeID: h.scope, WorkspaceID: "workspace", RepoPrefix: "app", ProjectID: "."}
	library.InitNodeID()
	require.NoError(h.t, h.graph.AddNodeContext(h.t.Context(), library))
	call := &basetypes.Edge{Kind: basetypes.EdgeCalls, From: h.ids["owner"], To: library.ID, SourceFile: "flow", Line: line, SourceCol: 1,
		Meta: map[string]any{basetypes.MetaCallerCallable: h.ids["owner"], basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: site}}
	result := graph_store.CloneEdge(call)
	result.Kind, result.From, result.To = basetypes.EdgeReturnsTo, call.To, h.ids[output]
	result.Meta[basetypes.MetaReturnsToCall], result.Meta[basetypes.MetaReturnPosition] = true, 0
	h.add(call)
	h.add(result)
	return call, result
}

// argument preserves exact call identity when selecting a callback, handle or input slot.
func (h asyncLifecycleGraph) argument(call *basetypes.Edge, source string, position int) *basetypes.Edge {
	edge := graph_store.CloneEdge(call)
	edge.Kind, edge.From = basetypes.EdgeArgOf, h.ids[source]
	edge.Meta[basetypes.MetaArgIndex] = position
	h.add(edge)
	return edge
}

// callbackResults inspects only uncertain execution boundaries created by the real materializer.
func (h asyncLifecycleGraph) callbackResults(output string) []*basetypes.Edge {
	edges, err := graph_store.ReadOutEdgesStrict(h.t.Context(), h.graph, h.ids["callback"])
	require.NoError(h.t, err)
	var results []*basetypes.Edge
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeReturnsTo && edge.To == h.ids[output] {
			require.Equal(h.t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
			require.Equal(h.t, basetypes.ValueAssumptionAsync, edge.Meta[basetypes.MetaValueAssumption])
			require.Equal(h.t, true, edge.Meta[basetypes.MetaAsyncCallbackInvocation])
			results = append(results, edge)
		}
	}
	return results
}

// TestAsyncCallbackCoordinator covers actual callback selection, call isolation and recorded budget exhaustion.
func TestAsyncCallbackCoordinator(t *testing.T) {
	for _, name := range []string{"invoked", "wrong occurrence", "budget", "recorded budget", "record error", "limit error", "cancel"} {
		t.Run(name, func(t *testing.T) {
			h := newAsyncLifecycleGraph(t, basetypes.LanguageJava)
			target := basetypes.ToNode{Language: basetypes.LanguageJava, NodeKind: basetypes.KindMethod, PkgName: "java.util.concurrent", TypeName: "CompletableFuture", Name: "supplyAsync"}
			call, result := h.invocation(target, "schedule", "handle", 2)
			argument := h.argument(call, "callback", 1)
			callees, err := readAsyncCallees(t.Context(), h.graph, []*basetypes.Edge{result}, []*basetypes.Edge{argument})
			require.NoError(t, err)
			policy := asyncReceiverContext{counts: map[string]int{}, callees: callees}
			ctx, sentinel := t.Context(), errors.New("async policy failed")
			var wantError error
			switch name {
			case "wrong occurrence":
				argument.Meta[basetypes.MetaOccurrenceID] = "different"
			case "budget", "recorded budget", "record error":
				policy.limits = func(string) (int, error) { return 1, nil }
				policy.counts[h.ids["owner"]] = 1
				if name == "budget" {
					wantError = &resolver.ValueBindingBudgetError{}
				}
				if name == "recorded budget" {
					policy.recordBudget = func(b *resolver.ValueBindingBudgetError) error {
						require.Equal(t, "async_callback_binding", b.Operation)
						return nil
					}
				}
				if name == "record error" {
					policy.recordBudget = func(*resolver.ValueBindingBudgetError) error { return sentinel }
					wantError = sentinel
				}
			case "limit error":
				policy.limits = func(string) (int, error) { return 0, sentinel }
				wantError = sentinel
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				wantError = context.Canceled
			}
			err = materializeAsyncCallbacks(ctx, h.graph, []*basetypes.Edge{result}, []*basetypes.Edge{argument}, policy)
			if name == "budget" {
				require.EqualError(t, err, basetypes.GapValueBindingBudget)
			} else if wantError != nil {
				require.ErrorIs(t, err, wantError)
			} else {
				require.NoError(t, err)
			}
			if name == "invoked" {
				require.Len(t, h.callbackResults("handle"), 1)
			} else {
				require.Empty(t, h.callbackResults("handle"))
			}
		})
	}
}

// TestAsyncDeferredLifecycle requires activation of the same instance before reading the stored callback return.
func TestAsyncDeferredLifecycle(t *testing.T) {
	for _, name := range []string{"started", "not started", "other instance", "later start", "same position", "constructor budget", "consume budget", "recorded budget"} {
		t.Run(name, func(t *testing.T) {
			h := newAsyncLifecycleGraph(t, basetypes.LanguagePHP)
			constructor := basetypes.ToNode{Language: basetypes.LanguagePHP, NodeKind: basetypes.KindFunction, PkgName: "builtins", Name: "fiber"}
			call, saved := h.invocation(constructor, "construct", "handle", 2)
			argument := h.argument(call, "callback", 1)
			start := basetypes.ToNode{Language: basetypes.LanguagePHP, NodeKind: basetypes.KindMethod, PkgName: "builtins", TypeName: "fiber", Name: "start"}
			activation, _ := h.invocation(start, "activate", "other", 3)
			_, err := h.graph.RemoveEdgeContext(t.Context(), activation.From, activation.To, activation.Kind)
			require.NoError(t, err)
			activation.Meta[basetypes.MetaCallReceiverValues] = []string{h.ids["handle"]}
			if name == "not started" {
				activation.Kind = basetypes.EdgeValueFlow
			}
			if name == "other instance" {
				activation.Meta[basetypes.MetaCallReceiverValues] = []string{h.ids["other"]}
			}
			if name == "later start" {
				activation.Line = 5
			}
			if name == "same position" {
				activation.Line = 4
			}
			h.add(activation)
			getter := start
			getter.Name = "getReturn"
			_, consumed := h.invocation(getter, "consume", "output", 4)
			consumed.Meta[basetypes.MetaCallReceiverValues] = []string{h.ids["handle"]}
			returns, arguments := []*basetypes.Edge{saved, consumed}, []*basetypes.Edge{argument}
			callees, err := readAsyncCallees(t.Context(), h.graph, returns, arguments)
			require.NoError(t, err)
			policy := asyncReceiverContext{counts: map[string]int{}, callees: callees}
			if name == "constructor budget" || name == "consume budget" || name == "recorded budget" {
				policy.limits = func(string) (int, error) { return 1, nil }
				if name == "constructor budget" {
					policy.counts[h.ids["owner"]] = 1
				}
				if name == "recorded budget" {
					policy.recordBudget = func(*resolver.ValueBindingBudgetError) error { return nil }
				}
			}
			err = materializeAsyncDeferred(t.Context(), h.graph, returns, arguments, policy)
			if name == "constructor budget" || name == "consume budget" {
				require.EqualError(t, err, basetypes.GapValueBindingBudget)
			} else {
				require.NoError(t, err)
			}
			if name == "started" {
				require.Len(t, h.callbackResults("output"), 1)
			} else {
				require.Empty(t, h.callbackResults("output"))
			}
			require.Empty(t, h.callbackResults("handle"), "construction stores identity without executing the callback")
		})
	}
}

// TestAsyncCommunicationCoordinator follows an explicit pthread handle and keeps input, callback and join result distinct.
func TestAsyncCommunicationCoordinator(t *testing.T) {
	for _, name := range []string{"joined", "wrong callback occurrence", "missing input parameter", "create budget", "join budget", "recorded budget"} {
		t.Run(name, func(t *testing.T) {
			h := newAsyncLifecycleGraph(t, basetypes.LanguageC)
			create := basetypes.ToNode{Language: basetypes.LanguageC, NodeKind: basetypes.KindFunction, PkgName: "pthread.h", Name: "pthread_create"}
			call, _ := h.invocation(create, "create", "other", 2)
			callback := h.argument(call, "callback", 3)
			arguments := []*basetypes.Edge{h.argument(call, "handle", 1), callback, h.argument(call, "input", 4)}
			join := create
			join.Name = "pthread_join"
			joinCall, _ := h.invocation(join, "join", "other", 4)
			arguments = append(arguments, h.argument(joinCall, "handle", 1), h.argument(joinCall, "output", 2))
			if name == "wrong callback occurrence" {
				callback.Meta[basetypes.MetaOccurrenceID] = "different"
			}
			if name == "missing input parameter" {
				_, err := h.graph.RemoveEdgeContext(t.Context(), h.ids["parameter"], h.ids["callback"], basetypes.EdgeParamOf)
				require.NoError(t, err)
			}
			callees, err := readAsyncCallees(t.Context(), h.graph, nil, arguments)
			require.NoError(t, err)
			policy := asyncReceiverContext{counts: map[string]int{}, callees: callees}
			if name == "create budget" || name == "join budget" || name == "recorded budget" {
				policy.limits = func(string) (int, error) { return 1, nil }
				if name == "create budget" {
					policy.counts[h.ids["owner"]] = 1
				}
				if name == "recorded budget" {
					policy.recordBudget = func(*resolver.ValueBindingBudgetError) error { return nil }
				}
			}
			err = materializeAsyncCommunication(t.Context(), h.graph, arguments, policy)
			if name == "missing input parameter" {
				require.EqualError(t, err, basetypes.GapValueDefinitionMissing)
			} else if name == "create budget" || name == "join budget" {
				require.EqualError(t, err, basetypes.GapValueBindingBudget)
			} else {
				require.NoError(t, err)
			}
			if name == "joined" {
				require.Len(t, h.callbackResults("handle"), 1)
				edges, err := graph_store.ReadOutEdgesStrict(t.Context(), h.graph, h.ids["handle"])
				require.NoError(t, err)
				var communication bool
				for _, edge := range edges {
					if edge.To == h.ids["output"] && edge.Kind == basetypes.EdgeValueFlow {
						communication = true
						require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
					}
				}
				require.True(t, communication)
			}
		})
	}
}
