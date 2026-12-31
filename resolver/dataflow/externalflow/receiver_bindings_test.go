package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestBoundDefaultReceiverState exercises allocation proof and mutations through independent lexical aliases.
func TestBoundDefaultReceiverState(t *testing.T) {
	for _, name := range []string{"zero", "unknown parameter", "parameter write", "candidate", "assumption", "multiple objects", "multiple bindings", "future binding", "loop binding", "missing position", "foreign owner", "foreign scope", "alias mutation", "later alias mutation", "alias field write", "different allocation", "cancel", "budget"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			owner := stateTestNode(t, "owner")
			owner.Kind = basetypes.KindFunction
			owner.Meta[basetypes.MetaConservativeValueFlow] = true
			owner.InitNodeID()
			client, alias, allocation := stateTestNode(t, "client"), stateTestNode(t, "alias"), stateTestNode(t, "allocation")
			allocation.Meta[basetypes.MetaValueZeroInitialized] = true
			use := stateTestCall("Get", "Client", 10)
			use.From = owner.ID
			arity := basetypes.ExactArity(2)
			use.ArgCount = &arity
			use.To = (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Get", TypeName: "Client", PkgName: "github.com/valyala/fasthttp", Language: basetypes.LanguageGo, IsResolved: true}).InitToNodeID()
			use.Meta[basetypes.MetaCallReceiverValues] = []string{client.ID}
			binding := func(name, target, object string) *basetypes.Node {
				node := stateTestNode(t, name)
				node.StartLine, node.StartCol, node.EndLine, node.EndCol = 2, 5, 2, 15
				node.Meta = map[string]any{basetypes.MetaCallerCallable: use.From, basetypes.MetaValueAccess: basetypes.ValueAccessBind, basetypes.MetaValueBindingTarget: target, basetypes.MetaMemoryLocation: object}
				return node
			}
			ref := binding("client binding", client.ID, allocation.ID)
			aliasRef := binding("alias binding", alias.ID, allocation.ID)
			nodes := []*basetypes.Node{owner, client, alias, allocation, ref, aliasRef}
			calls := []Invocation{{Call: use}}
			want := name == "zero" || name == "later alias mutation" || name == "different allocation"
			ctx := t.Context()
			var expectedErr error
			var dependency string
			pass := materializer{graph: graph, used: map[string]int{}}
			switch name {
			case "unknown parameter", "parameter write":
				client.Kind = basetypes.KindParam
				client.InitNodeID()
				use.Meta[basetypes.MetaCallReceiverValues] = []string{client.ID}
				ref.Meta[basetypes.MetaValueBindingTarget] = client.ID
				if name == "parameter write" {
					write := stateTestNode(t, "parameterWrite")
					write.StartLine = 3
					write.InitNodeID()
					write.Meta = map[string]any{basetypes.MetaCallerCallable: use.From, basetypes.MetaMemoryLocation: client.ID, basetypes.MetaValueAccess: basetypes.ValueAccessWrite}
					nodes = append(nodes, write)
					dependency = write.ID
				}
			case "candidate":
				ref.Meta[basetypes.MetaCandidate] = true
			case "assumption":
				ref.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionControlFlow
			case "multiple objects":
				ref.Meta[basetypes.MetaValuePossibleObjects] = []string{allocation.ID, alias.ID}
			case "multiple bindings":
				nodes = append(nodes, binding("other binding", client.ID, alias.ID))
			case "future binding":
				ref.StartLine, ref.EndLine = 11, 11
			case "loop binding":
				ref.Meta[basetypes.MetaLoopDepth] = 1
			case "missing position":
				ref.EndCol = 0
			case "foreign owner":
				ref.Meta[basetypes.MetaCallerCallable] = "other"
			case "foreign scope":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, nil }
			case "alias field write":
				write := stateTestNode(t, "write")
				write.StartLine = 3
				write.Meta = map[string]any{basetypes.MetaCallerCallable: use.From, basetypes.MetaMemoryLocation: allocation.ID, basetypes.MetaValueAccess: basetypes.ValueAccessWrite}
				nodes = append(nodes, write)
			case "alias mutation", "later alias mutation", "different allocation":
				mutation := stateTestCall("Configure", "Client", 3)
				mutation.From = use.From
				mutation.Meta[basetypes.MetaCallReceiverValues] = []string{alias.ID}
				if name == "later alias mutation" {
					mutation.Line = 11
				}
				if name == "different allocation" {
					aliasRef.Meta[basetypes.MetaMemoryLocation] = alias.ID
				}
				calls = append(calls, Invocation{Call: mutation})
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				expectedErr = context.Canceled
			case "budget":
				expectedErr = errors.New("receiver budget")
				pass.policy.Admit = func(string) error { return expectedErr }
			}
			for _, node := range nodes {
				node.InitNodeID()
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			pass.indexReceiverState(calls)
			got, err := pass.defaultReceiver(ctx, Invocation{Call: use})
			if expectedErr != nil {
				require.ErrorIs(t, err, expectedErr)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, want, got)
			if dependency != "" {
				require.True(t, pass.stateDependencies[basetypes.StableEdgeSignature(use)][dependency], "rejecting a parameter must retain its configuration dependency")
			}
		})
	}
}
