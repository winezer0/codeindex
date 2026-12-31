package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// TestReceiverContentPreservesCandidateSlots checks output identity, ordering and failed backend boundaries.
func TestReceiverContentPreservesCandidateSlots(t *testing.T) {
	for _, name := range []string{"actual", "other slot", "missing slot", "no results", "no receiver port", "field port", "future", "loop", "wrong occurrence", "foreign", "scope error", "budget", "write error"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			invocation := modelOriginInvocation(t, graph)
			object := stateTestNode(t, "builder")
			invocation.Call.Meta[basetypes.MetaCallReceiverValues] = []string{object.ID}
			invocation.Call.SourceFile = "state.go"
			invocation.Results[0].SourceFile = "state.go"
			invocation.Results[0].Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
			invocation.Results[0].Meta[basetypes.MetaIndependentReturn] = true
			mutation := executionTestCall(invocation.Call.From, "opaque", "mutate", 2)
			mutation.Meta[basetypes.MetaCallReceiverValues] = []string{object.ID}
			input := invocation.Arguments[0].From
			write := Invocation{Call: mutation, Arguments: []*basetypes.Edge{executionTestArgument(mutation, input, "opaque", 1)}}
			model := &basetypes.ContentModel{ID: "receiver.consume", Version: 1, Effects: []basetypes.ContentEffect{{
				From: basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}, To: basetypes.ContentPort{Kind: basetypes.ContentPortReturn, Position: 0}}}}
			pass := materializer{graph: graph, used: map[string]int{}, files: map[string][]*basetypes.Node{}, policy: Policy{
				ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }}}
			pass.indexReceiverState([]Invocation{write, invocation})
			sentinel := errors.New("receiver content unavailable")
			var wantError error
			want := true
			switch name {
			case "other slot":
				invocation.Results[0].Meta[basetypes.MetaReturnPosition] = 1
				want = false
			case "missing slot":
				delete(invocation.Results[0].Meta, basetypes.MetaReturnPosition)
				want = false
			case "no results":
				invocation.Results = nil
				want = false
			case "no receiver port":
				model.Effects[0].From.Kind = basetypes.ContentPortArgument
				want = false
			case "field port":
				model.Effects[0].From.Field = "Body"
				want = false
			case "future":
				mutation.Line = 20
				want = false
			case "loop":
				mutation.Line = 20
				mutation.Meta[basetypes.MetaLoopDepth] = 1
			case "wrong occurrence":
				write.Arguments[0].Meta[basetypes.MetaOccurrenceID] = "different"
				want = false
			case "foreign":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, nil }
				want = false
			case "scope error":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
				wantError = sentinel
			case "budget":
				pass.policy.Admit = func(string) error { return sentinel }
				wantError = sentinel
			case "write error":
				pass.graph = callbackWriteFailure{ContextGraphWriter: graph, mode: "edge", err: sentinel}
				wantError = sentinel
			}
			for _, argument := range write.Arguments {
				argument.Line = mutation.Line
			}
			var before *basetypes.Edge
			if len(invocation.Results) > 0 {
				before = graphcopy.CloneEdge(invocation.Results[0])
			}
			err := pass.retainReceiverContent(t.Context(), invocation, model)
			if wantError != nil {
				require.ErrorIs(t, err, wantError)
				return
			}
			require.NoError(t, err)
			if before != nil {
				require.Equal(t, before, invocation.Results[0])
			}
			rows, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
			require.NoError(t, err)
			var edges []*basetypes.Edge
			for edge := range rows {
				edges = append(edges, edge)
			}
			if !want {
				require.Empty(t, edges)
				return
			}
			require.Len(t, edges, 1)
			edge := edges[0]
			require.Equal(t, input, edge.From)
			require.Equal(t, before.To, edge.To)
			require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
			require.Equal(t, true, edge.Meta[basetypes.MetaCandidate])
			require.NotContains(t, edge.Meta, basetypes.MetaIndependentReturn)
			require.Equal(t, before.Meta[basetypes.MetaCallSiteID], edge.Meta[basetypes.MetaCallSiteID])
			require.Equal(t, before.Meta[basetypes.MetaOccurrenceID], edge.Meta[basetypes.MetaOccurrenceID])
			require.Equal(t, 0, edge.Meta[basetypes.MetaReturnPosition])
		})
	}
}
