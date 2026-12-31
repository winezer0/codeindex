package externalflow

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// TestReturnedLocalReceiverWalk follows a helper's recorded reference at its return horizon under one caller budget.
func TestReturnedLocalReceiverWalk(t *testing.T) {
	for _, name := range []string{"local", "read at return", "assignment at return", "future read", "future binding", "unknown return position", "wrong slot", "foreign", "scope error", "read error", "budget", "cancel", "cycle"} {
		t.Run(name, func(t *testing.T) {
			owner := executionTestNode(t, "owner", basetypes.KindFunction)
			helper := executionTestNode(t, "helper", basetypes.KindFunction)
			parameter := executionTestNode(t, "parameter", basetypes.KindParam)
			local, output, input := stateTestNode(t, "local"), stateTestNode(t, "output"), stateTestNode(t, "input")
			call, use := executionTestCall(owner.ID, helper.ID, "identity", 2), executionTestCall(owner.ID, "opaque", "consume", 10)
			result := graphcopy.CloneEdge(call)
			result.Kind, result.From, result.To = basetypes.EdgeReturnsTo, helper.ID, output.ID
			result.Meta[basetypes.MetaCallerCallable], result.Meta[basetypes.MetaReturnPosition], result.Meta[basetypes.MetaReturnsToCall] = owner.ID, 0, true
			returned := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: local.ID, To: helper.ID, SourceFile: "state.go", Line: 5, SourceCol: 1,
				Meta: map[string]any{basetypes.MetaReturnPosition: 0}}
			binding := stateTestNode(t, "reference")
			binding.StartLine, binding.EndLine, binding.EndCol = 3, 3, 8
			binding.Meta = map[string]any{basetypes.MetaCallerCallable: helper.ID, basetypes.MetaValueAccess: basetypes.ValueAccessBind,
				basetypes.MetaValueBindingTarget: local.ID, basetypes.MetaMemoryLocation: parameter.ID}
			facts := &ExecutionFacts{Calls: []*basetypes.Edge{call}, Returns: []*basetypes.Edge{result}, ReturnAliases: []*basetypes.Edge{returned},
				Arguments: []*basetypes.Edge{executionTestArgument(call, input.ID, parameter.ID, 1)}}
			graph := graph_memory.New()
			require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{owner, helper, parameter, local, output, input}, nil))
			pass := materializer{graph: graph, used: map[string]int{}, files: map[string][]*basetypes.Node{"state.go": {binding}},
				policy: Policy{Execution: facts, ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }}}
			ctx, sentinel := t.Context(), errors.New("returned reference unavailable")
			var wantError error
			want := name == "local" || name == "read at return"
			switch name {
			case "read at return", "future read":
				binding.StartLine, binding.StartCol = returned.Line, returned.SourceCol
				binding.Meta[basetypes.MetaMemoryLocation] = local.ID
				binding.Meta[basetypes.MetaValuePossibleObjects] = []string{parameter.ID}
				if name == "future read" {
					binding.StartCol++
				}
			case "assignment at return":
				binding.StartLine, binding.StartCol = returned.Line, returned.SourceCol
			case "future binding":
				binding.StartLine = 6
			case "unknown return position":
				returned.SourceCol = 0
			case "wrong slot":
				returned.Meta[basetypes.MetaReturnPosition] = 1
			case "foreign":
				pass.policy.ValuesMatchOwner = func(_ context.Context, current string, _ []string) (bool, error) { return current != helper.ID, nil }
			case "scope error":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
				wantError = sentinel
			case "read error":
				pass.files = nil
				pass.graph = originReadFailure{ContextGraphWriter: pass.graph, mode: "file", err: sentinel}
				wantError = sentinel
			case "budget":
				pass.policy.Admit = func(current string) error {
					if current == owner.ID {
						return sentinel
					}
					return nil
				}
				wantError = sentinel
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				wantError = context.Canceled
			case "cycle":
				binding.Meta[basetypes.MetaMemoryLocation] = local.ID
			}
			aliases, err := pass.receiverAliasValues(ctx, use, output.ID)
			if wantError != nil {
				require.ErrorIs(t, err, wantError)
				return
			}
			require.NoError(t, err)
			require.Equal(t, want, slices.Contains(aliases, input.ID))
		})
	}
}
