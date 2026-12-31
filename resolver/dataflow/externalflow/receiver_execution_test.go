package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// executionTestNode gives each local callable and parameter an actual canonical identity.
func executionTestNode(t *testing.T, name string, kind basetypes.NodeKind) *basetypes.Node {
	node := stateTestNode(t, name)
	node.Kind = kind
	node.InitNodeID()
	return node
}

// executionTestCall binds a concrete execution occurrence independently of target spelling.
func executionTestCall(owner, target, site string, line int) *basetypes.Edge {
	return &basetypes.Edge{From: owner, To: target, Kind: basetypes.EdgeCalls, SourceFile: "state.go", Line: line, SourceCol: 1,
		Meta: map[string]any{basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: site}}
}

// executionTestArgument keeps parameter bindings tied to their exact caller occurrence.
func executionTestArgument(call *basetypes.Edge, source, parameter string, position int) *basetypes.Edge {
	edge := graphcopy.CloneEdge(call)
	edge.Kind, edge.From, edge.To = basetypes.EdgeArgOf, source, parameter
	edge.Meta[basetypes.MetaCallerCallable], edge.Meta[basetypes.MetaCalleeTarget] = call.From, call.To
	edge.Meta[basetypes.MetaArgIndex] = position
	return edge
}

// TestReceiverExecutionRetainsActualMutationInputs exercises cross-owner execution and uncertainty boundaries.
func TestReceiverExecutionRetainsActualMutationInputs(t *testing.T) {
	for _, name := range []string{"direct", "nested", "capture", "spawn", "later", "loop", "wrong occurrence", "candidate binding", "cycle", "foreign scope", "scope error", "budget", "cancel", "missing receiver"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			owner, child := executionTestNode(t, "root", basetypes.KindFunction), executionTestNode(t, "configure", basetypes.KindFunction)
			object, payload := stateTestNode(t, "client"), stateTestNode(t, "payload")
			receiver, input := executionTestNode(t, "receiver", basetypes.KindParam), executionTestNode(t, "input", basetypes.KindParam)
			for _, node := range []*basetypes.Node{owner, child, object, payload, receiver, input} {
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			use := executionTestCall(owner.ID, "opaque", "use", 10)
			call := executionTestCall(owner.ID, child.ID, "configure", 2)
			arguments := []*basetypes.Edge{executionTestArgument(call, object.ID, receiver.ID, 1), executionTestArgument(call, payload.ID, input.ID, 2)}
			mutation := executionTestCall(child.ID, "opaque", "mutation", 3)
			mutation.Meta[basetypes.MetaCallReceiverValues] = []string{receiver.ID}
			invocation := Invocation{Call: mutation, Arguments: []*basetypes.Edge{executionTestArgument(mutation, input.ID, "opaque", 1)}}
			facts := &ExecutionFacts{Calls: []*basetypes.Edge{call}, Arguments: arguments}
			pass := materializer{graph: graph, used: map[string]int{}, files: map[string][]*basetypes.Node{}, policy: Policy{
				Execution: facts, ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil }}}
			pass.indexReceiverState([]Invocation{invocation})
			ctx := t.Context()
			sentinel := errors.New("execution unavailable")
			var wantError error
			want := true
			switch name {
			case "nested":
				middle := executionTestNode(t, "middle", basetypes.KindFunction)
				require.NoError(t, graph.AddNodeContext(t.Context(), middle))
				parent := executionTestCall(owner.ID, middle.ID, "middle", 1)
				call.From = middle.ID
				for _, argument := range arguments {
					argument.Meta[basetypes.MetaCallerCallable] = middle.ID
				}
				facts.Calls = append(facts.Calls, parent)
			case "capture":
				mutation.Meta[basetypes.MetaCallReceiverValues] = []string{object.ID}
				invocation.Arguments[0].From = payload.ID
				facts.Arguments = nil
				facts.Captures = []*basetypes.Edge{{From: child.ID, To: object.ID, Kind: basetypes.EdgeCaptures}, {From: child.ID, To: payload.ID, Kind: basetypes.EdgeCaptures}}
			case "spawn":
				spawn := graphcopy.CloneEdge(call)
				spawn.Kind = basetypes.EdgeSpawns
				facts.Spawns = []*basetypes.Edge{spawn}
			case "later":
				call.Line = 11
				want = false
			case "loop":
				call.Line = 11
				call.Meta[basetypes.MetaLoopDepth] = 1
			case "wrong occurrence":
				arguments[0].Meta[basetypes.MetaOccurrenceID] = "different"
				want = false
			case "candidate binding":
				arguments[0].Meta[basetypes.MetaCandidate] = true
				want = false
			case "cycle":
				facts.Calls = append(facts.Calls, executionTestCall(child.ID, child.ID, "cycle", 1))
			case "foreign scope":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, nil }
				want = false
			case "scope error":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
				wantError = sentinel
			case "budget":
				pass.policy.Admit = func(string) error { return sentinel }
				wantError = sentinel
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				wantError = context.Canceled
			case "missing receiver":
				delete(mutation.Meta, basetypes.MetaCallReceiverValues)
				want = false
			}
			if name == "later" || name == "loop" {
				for _, argument := range arguments {
					argument.Line = call.Line
				}
			}
			contexts, err := pass.receiverExecutionContexts(ctx, use, invocation)
			if wantError != nil {
				require.ErrorIs(t, err, wantError)
				return
			}
			require.NoError(t, err)
			if !want {
				require.Empty(t, contexts)
				return
			}
			require.Len(t, contexts, 1)
			require.Equal(t, object.ID, contexts[0].receiver)
			require.Equal(t, []string{payload.ID}, contexts[0].sources)
			require.Equal(t, name == "spawn", contexts[0].spawned)
			mutations, err := pass.receiverStateMutations(ctx, use, object.ID)
			require.NoError(t, err)
			require.Len(t, mutations, 1)
			require.True(t, mutations[0].crossOwner)
			require.Same(t, mutation, mutations[0].invocation.Call)
			require.Equal(t, []string{payload.ID}, mutations[0].sources)
		})
	}
}

// TestReturnedReceiverAliasesRequireExactOccurrence prevents return aliases from crossing slots or callers.
func TestReturnedReceiverAliasesRequireExactOccurrence(t *testing.T) {
	for _, name := range []string{"exact", "different slot", "different caller", "missing occurrence", "future", "budget"} {
		t.Run(name, func(t *testing.T) {
			owner, target := executionTestNode(t, "owner", basetypes.KindFunction), executionTestNode(t, "identity", basetypes.KindFunction)
			parameter, value, output := executionTestNode(t, "parameter", basetypes.KindParam), stateTestNode(t, "value"), stateTestNode(t, "output")
			call, use := executionTestCall(owner.ID, target.ID, "identity", 2), executionTestCall(owner.ID, "opaque", "use", 10)
			binding := graphcopy.CloneEdge(call)
			binding.Kind, binding.From, binding.To = basetypes.EdgeReturnsTo, target.ID, output.ID
			binding.Meta[basetypes.MetaCallerCallable], binding.Meta[basetypes.MetaReturnPosition], binding.Meta[basetypes.MetaReturnsToCall] = owner.ID, 0, true
			alias := &basetypes.Edge{From: parameter.ID, To: target.ID, Kind: basetypes.EdgeValueFlow, Meta: map[string]any{basetypes.MetaReturnPosition: 0}}
			graph := graph_memory.New()
			require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{owner, target, parameter, value, output}, nil))
			pass := materializer{graph: graph, policy: Policy{Execution: &ExecutionFacts{Calls: []*basetypes.Edge{call}, Returns: []*basetypes.Edge{binding}, ReturnAliases: []*basetypes.Edge{alias}, Arguments: []*basetypes.Edge{executionTestArgument(call, value.ID, parameter.ID, 1)}},
				ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil }}}
			sentinel := errors.New("alias budget")
			switch name {
			case "different slot":
				alias.Meta[basetypes.MetaReturnPosition] = 1
			case "different caller":
				binding.Meta[basetypes.MetaCallerCallable] = target.ID
			case "missing occurrence":
				delete(binding.Meta, basetypes.MetaOccurrenceID)
			case "future":
				call.Line, binding.Line = 11, 11
			case "budget":
				pass.policy.Admit = func(string) error { return sentinel }
			}
			aliases, err := pass.returnedReceiverAliases(t.Context(), use, output.ID)
			if name == "budget" {
				require.ErrorIs(t, err, sentinel)
				return
			}
			require.NoError(t, err)
			if name == "exact" {
				require.Equal(t, []string{value.ID}, aliases)
			} else {
				require.Empty(t, aliases)
			}
		})
	}
}
