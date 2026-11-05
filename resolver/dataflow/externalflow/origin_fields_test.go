package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestActualFieldOriginInputs rejects ambiguous, foreign and uncertain property provenance.
func TestActualFieldOriginInputs(t *testing.T) {
	for _, name := range []string{"valid", "copied", "other field", "other owner", "other file", "future", "unknown position", "parameter", "multiple", "scope", "scope error", "budget error", "canceled"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			node := stateTestNode(t, "body")
			if name == "parameter" {
				node.Kind = basetypes.KindParam
				node.ID = ""
				node.InitNodeID()
			}
			require.NoError(t, graph.AddNodeContext(t.Context(), node))
			response := stateTestNode(t, "response")
			require.NoError(t, graph.AddNodeContext(t.Context(), response))
			use := stateTestCall("string", "ResponseBody", 10)
			use.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
			edge := &basetypes.Edge{From: response.ID, To: node.ID, Kind: basetypes.EdgeValueFlow, SourceFile: "state.go", Line: 3, SourceCol: 1,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaFieldPath: "body", basetypes.MetaValueAssumption: basetypes.ValueAssumptionOpaqueField}}
			sentinel := errors.New("field authority unavailable")
			policy := Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return name != "scope", nil }}
			ctx := t.Context()
			switch name {
			case "copied":
				access := stateTestNode(t, "access")
				require.NoError(t, graph.AddNodeContext(ctx, access))
				copy := &basetypes.Edge{From: access.ID, To: node.ID, Kind: basetypes.EdgeValueFlow, SourceFile: "state.go", Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaCallerCallable: "owner"}}
				require.NoError(t, graph.AddEdgeContext(ctx, copy))
				edge.To = access.ID
			case "other field":
				edge.Meta[basetypes.MetaFieldPath] = "headers"
			case "other owner":
				edge.Meta[basetypes.MetaCallerCallable] = "other"
			case "other file":
				edge.SourceFile = "other.go"
			case "future":
				edge.Line = 11
			case "unknown position":
				edge.SourceCol = 0
			case "multiple":
				other := stateTestNode(t, "other")
				require.NoError(t, graph.AddNodeContext(ctx, other))
				require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: other.ID, To: node.ID, Kind: basetypes.EdgeValueFlow, Line: 4}))
			case "scope error":
				policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
			case "budget error":
				policy.Admit = func(string) error { return sentinel }
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			require.NoError(t, graph.AddEdgeContext(t.Context(), edge))
			pass := materializer{graph: graph, policy: policy, used: map[string]int{}, files: map[string][]*basetypes.Node{"state.go": {}}}
			input, known, err := pass.actualOriginInput(ctx, Invocation{Call: use}, basetypes.ContentOrigin{Port: basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}, ResultField: "body"})
			if name == "scope error" || name == "budget error" {
				require.ErrorIs(t, err, sentinel)
				return
			}
			if name == "canceled" {
				require.ErrorIs(t, err, context.Canceled)
				return
			}
			require.NoError(t, err)
			require.Equal(t, name == "valid" || name == "copied", known)
			if known {
				require.Equal(t, response.ID, input.object)
				require.Equal(t, edge, input.field)
			}
		})
	}
}
