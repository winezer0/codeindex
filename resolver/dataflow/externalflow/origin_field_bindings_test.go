package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestBoundFieldInputEdge requires exact persisted object identity for duplicate field facts.
func TestBoundFieldInputEdge(t *testing.T) {
	for _, name := range []string{"bound", "reversed", "missing", "rebound", "other object", "ambiguous", "unknown column", "other file", "other owner", "other read", "other field", "unrelated source", "multiple origins", "scope", "scope error", "file error", "budget error", "canceled"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			use, producer := stateTestCall("consume", "Body", 10), stateTestCall("execute", "Call", 2)
			result, object, body := stateTestNode(t, "response"), stateTestNode(t, "allocation"), stateTestNode(t, "body")
			for _, node := range []*basetypes.Node{result, object, body} {
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			binding := stateTestNode(t, "reference")
			binding.StartLine, binding.EndLine, binding.StartCol, binding.EndCol = 2, 2, 1, 20
			binding.Meta = map[string]any{basetypes.MetaValueBindingTarget: result.ID, basetypes.MetaMemoryLocation: object.ID,
				basetypes.MetaCallerCallable: "owner", basetypes.MetaValueAccess: basetypes.ValueAccessBind}
			first := &basetypes.Edge{From: result.ID, To: body.ID, Kind: basetypes.EdgeValueFlow, SourceFile: "state.go", Line: 3, SourceCol: 1,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaFieldPath: "body", basetypes.MetaValueAssumption: basetypes.ValueAssumptionOpaqueField}}
			second := *first
			second.From = object.ID
			second.Meta = map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaFieldPath: "body", basetypes.MetaValueAssumption: basetypes.ValueAssumptionOpaqueField}
			origin := Invocation{Call: producer}
			policy := Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }}
			pass := materializer{graph: graph, policy: policy, used: map[string]int{}, files: map[string][]*basetypes.Node{"state.go": {binding}},
				stateOrigins: map[string][]Invocation{result.ID: {origin}}}
			edges := []*basetypes.Edge{first, &second}
			sentinel := errors.New("field binding authority unavailable")
			ctx := t.Context()
			switch name {
			case "reversed":
				edges = []*basetypes.Edge{&second, first}
			case "missing":
				pass.files["state.go"] = nil
			case "rebound":
				pass.files["state.go"] = append(pass.files["state.go"], binding)
			case "other object":
				binding.Meta[basetypes.MetaMemoryLocation] = result.ID
			case "ambiguous":
				binding.Meta[basetypes.MetaValuePossibleObjects] = []string{object.ID, result.ID}
			case "unknown column":
				binding.StartCol = 0
			case "other file":
				binding.FilePath = "other.go"
			case "other owner":
				binding.Meta[basetypes.MetaCallerCallable] = "other"
			case "other read":
				second.SourceCol = 2
			case "other field":
				second.Meta[basetypes.MetaFieldPath] = "headers"
			case "unrelated source":
				edges = append(edges, first)
			case "multiple origins":
				pass.stateOrigins[result.ID] = append(pass.stateOrigins[result.ID], origin)
			case "scope", "scope error":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) {
					if name == "scope error" {
						return false, sentinel
					}
					return false, nil
				}
			case "file error":
				delete(pass.files, "state.go")
				pass.graph = originReadFailure{ContextGraphWriter: graph, mode: "file", err: sentinel}
			case "budget error":
				pass.policy.Admit = func(string) error { return sentinel }
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			selected, known, err := pass.boundFieldInputEdge(ctx, use, edges)
			if name == "scope error" || name == "file error" || name == "budget error" {
				require.ErrorIs(t, err, sentinel)
				return
			}
			if name == "canceled" {
				require.ErrorIs(t, err, context.Canceled)
				return
			}
			require.NoError(t, err)
			require.Equal(t, name == "bound" || name == "reversed", known)
			if known {
				require.Same(t, first, selected)
			}
		})
	}
}
