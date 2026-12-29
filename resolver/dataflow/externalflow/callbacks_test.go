package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

type callbackWriteFailure struct {
	graph_store.ContextGraphWriter
	mode string
	err  error
}

// AddEdgeContext injects a failed persistence operation after scope validation.
func (graph callbackWriteFailure) AddEdgeContext(ctx context.Context, edge *basetypes.Edge) error {
	if graph.mode == "edge" {
		return graph.err
	}
	return graph.ContextGraphWriter.AddEdgeContext(ctx, edge)
}

// AddNodeContext injects failed diagnostic persistence rather than losing the original gap.
func (graph callbackWriteFailure) AddNodeContext(ctx context.Context, node *basetypes.Node) error {
	if graph.mode == "diagnostic" {
		return graph.err
	}
	return graph.ContextGraphWriter.AddNodeContext(ctx, node)
}

// GetOutEdgesContext fails capture discovery without claiming the callback has no effects.
func (graph callbackWriteFailure) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	if graph.mode == "capture" {
		return nil, graph.err
	}
	return graph.ContextGraphWriter.GetOutEdgesContext(ctx, id)
}

// TestCallbackBindingPreservesCandidateEffects covers actual payload, receiver, captured output and result slots.
func TestCallbackBindingPreservesCandidateEffects(t *testing.T) {
	for _, name := range []string{"complete", "foreign scope", "scope error", "limit error", "budget", "admit", "capture binding", "edge", "diagnostic", "capture", "incoming", "node"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			owner, callback, external := executionTestNode(t, "owner", basetypes.KindFunction), executionTestNode(t, "callback", basetypes.KindClosure), executionTestNode(t, "external", basetypes.KindFunction)
			payload, receiver, output, write := stateTestNode(t, "payload"), stateTestNode(t, "receiver"), stateTestNode(t, "result"), stateTestNode(t, "write")
			parameter, missing, receiverParameter := executionTestNode(t, "parameter", basetypes.KindParam), executionTestNode(t, "missing", basetypes.KindParam), executionTestNode(t, "this", basetypes.KindParam)
			parameter.Meta[basetypes.MetaPosition] = 1
			receiverParameter.Meta[basetypes.MetaParameterKind] = basetypes.ParameterReceiver
			call := executionTestCall(owner.ID, external.ID, "register", 4)
			call.Meta[basetypes.MetaCallReceiverValues] = []string{receiver.ID}
			write.Meta = graphcopy.CloneMeta(call.Meta)
			write.Meta[basetypes.MetaCallerCallable], write.Meta[basetypes.MetaValueAccess], write.Meta[basetypes.MetaOutputArgument] = owner.ID, basetypes.ValueAccessWrite, 2
			for _, node := range []*basetypes.Node{owner, callback, external, payload, receiver, output, write, parameter, missing, receiverParameter} {
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			for _, node := range []*basetypes.Node{parameter, missing, receiverParameter} {
				require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: node.ID, To: callback.ID, Kind: basetypes.EdgeParamOf}))
			}
			require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: callback.ID, To: payload.ID, Kind: basetypes.EdgeCaptures}))
			callbackArg := executionTestArgument(call, callback.ID, external.ID, 1)
			result := graphcopy.CloneEdge(call)
			result.Kind, result.From, result.To = basetypes.EdgeReturnsTo, external.ID, output.ID
			result.Meta[basetypes.MetaCallerCallable], result.Meta[basetypes.MetaReturnPosition] = owner.ID, 0
			invocation := Invocation{Call: call, Arguments: []*basetypes.Edge{callbackArg, executionTestArgument(call, payload.ID, external.ID, 2)}, Results: []*basetypes.Edge{result}}
			sentinel := errors.New("callback unavailable")
			pass := materializer{graph: graph, used: map[string]int{}, callbacks: map[string]int{}, policy: Policy{
				ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil }}}
			var recorded *resolver.ValueBindingBudgetError
			switch name {
			case "foreign scope":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, nil }
			case "scope error":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
			case "limit error":
				pass.policy.CallbackLimit = func(string) (int, error) { return 0, sentinel }
			case "budget":
				pass.policy.CallbackLimit = func(string) (int, error) { return 0, nil }
				pass.policy.RecordBudget = func(budget *resolver.ValueBindingBudgetError) error { recorded = budget; return nil }
			case "admit":
				pass.policy.Admit = func(string) error { return sentinel }
			case "capture binding":
				pass.policy.BindCapture = func(context.Context, *basetypes.Edge) error { return sentinel }
			case "edge", "diagnostic", "capture":
				pass.graph = callbackWriteFailure{ContextGraphWriter: graph, mode: name, err: sentinel}
			case "incoming", "node":
				pass.graph = originReadFailure{ContextGraphWriter: graph, mode: name, err: sentinel}
			}
			err := pass.callbackInvocation(t.Context(), invocation, callbackArg, callback.ID)
			if name == "budget" {
				require.True(t, isRecordedBudget(err))
				require.NotNil(t, recorded)
				require.Equal(t, owner.ID, recorded.Diagnostic.NodeID)
				require.Equal(t, call.SourceFile, recorded.Diagnostic.FilePath)
				require.Equal(t, 4, recorded.Diagnostic.Line)
				return
			}
			if name != "complete" && name != "foreign scope" {
				require.ErrorIs(t, err, sentinel)
				return
			}
			require.NoError(t, err)
			if name == "foreign scope" {
				edges, err := graph.GetOutEdgesContext(t.Context(), owner.ID)
				require.NoError(t, err)
				require.Empty(t, edges)
				return
			}
			for _, pair := range []struct {
				from, to string
				kind     basetypes.EdgeKind
			}{
				{owner.ID, callback.ID, basetypes.EdgeCalls}, {payload.ID, parameter.ID, basetypes.EdgeArgOf},
				{receiver.ID, parameter.ID, basetypes.EdgeArgOf}, {callback.ID, output.ID, basetypes.EdgeReturnsTo}, {payload.ID, write.ID, basetypes.EdgeValueFlow},
			} {
				edges, err := graph.GetOutEdgesContext(t.Context(), pair.from)
				require.NoError(t, err)
				var found *basetypes.Edge
				for _, edge := range edges {
					if edge.To == pair.to && edge.Kind == pair.kind {
						found = edge
					}
				}
				require.NotNil(t, found)
				require.Equal(t, true, found.Meta[basetypes.MetaCandidate])
				require.Equal(t, basetypes.ValueProofCandidate, found.Meta[basetypes.MetaValueProof])
				require.Equal(t, basetypes.ValueAssumptionOpaqueCallback, found.Meta[basetypes.MetaValueAssumption])
				require.Equal(t, "register", found.Meta[basetypes.MetaCallSiteID])
			}
			persisted, err := graph.GetNodeContext(t.Context(), missing.ID)
			require.NoError(t, err)
			diagnostics, err := basetypes.ValueFlowDiagnostics(persisted)
			require.NoError(t, err)
			require.NotEmpty(t, diagnostics)
			require.Nil(t, call.Meta[basetypes.MetaCandidate])
		})
	}
}
