package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestProvenReceiverPreservation rejects unproved conditional and default-state declarations.
func TestProvenReceiverPreservation(t *testing.T) {
	for _, name := range []string{"unconditional", "unknown origin", "unknown default", "canceled"} {
		t.Run(name, func(t *testing.T) {
			pass := materializer{graph: graph_memory.New(), used: map[string]int{}}
			call := stateTestCall("extract", "Body", 4)
			model := &basetypes.ContentModel{PreservesReceiverState: true}
			if name == "unknown origin" {
				model.RequiredOrigins = []basetypes.ContentOrigin{{Port: basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}, Name: "receive"}}
			}
			if name == "unknown default" {
				model.RequiresDefaultReceiver = true
			}
			ctx := t.Context()
			if name == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			known, err := pass.provenReceiverPreservation(ctx, Invocation{Call: call}, model)
			if name == "canceled" {
				require.ErrorIs(t, err, context.Canceled)
				return
			}
			require.NoError(t, err)
			require.Equal(t, name == "unconditional", known)
		})
	}
}

// TestOriginHorizon checks ancestor mutations and preserves actual replacement arguments.
func TestOriginHorizon(t *testing.T) {
	for _, name := range []string{"between", "before", "after", "same extraction", "unknown", "loop", "foreign owner", "foreign file", "write", "canceled"} {
		t.Run(name, func(t *testing.T) {
			final, extracted, mutation := stateTestCall("consume", "Body", 10), stateTestCall("body", "Response", 4), stateTestCall("mutate", "Response", 6)
			mutation.Meta[basetypes.MetaCallReceiverValues] = []string{"response"}
			argument := &basetypes.Edge{From: "replacement", Kind: basetypes.EdgeArgOf}
			var writes []*basetypes.Node
			switch name {
			case "before":
				mutation.Line = 2
			case "after", "loop":
				mutation.Line = 12
			case "same extraction":
				mutation.Line = extracted.Line
			case "unknown":
				mutation.SourceCol = 0
			case "foreign owner":
				mutation.From = "other"
			case "foreign file":
				mutation.SourceFile = "other.go"
			case "write":
				writes = []*basetypes.Node{{ID: "write", StartLine: 7, StartCol: 1, Meta: map[string]any{basetypes.MetaMemoryLocation: "response", basetypes.MetaCallerCallable: final.From, basetypes.MetaValueAccess: basetypes.ValueAccessWrite}}}
				mutation.Line = 12
			}
			if name == "loop" {
				mutation.Meta[basetypes.MetaLoopDepth] = 1
			}
			pass := materializer{graph: graph_memory.New(), used: map[string]int{}, files: map[string][]*basetypes.Node{final.SourceFile: writes}}
			pass.indexReceiverState([]Invocation{{Call: mutation, Arguments: []*basetypes.Edge{argument}}})
			ctx := t.Context()
			if name == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			got, err := pass.originHorizonUnchanged(ctx, final, extracted, "response")
			if name == "canceled" {
				require.ErrorIs(t, err, context.Canceled)
				return
			}
			require.NoError(t, err)
			require.Equal(t, name == "before" || name == "after" || name == "same extraction" || name == "foreign owner" || name == "foreign file", got)
			if name == "between" {
				require.Equal(t, map[string]bool{"response": true, "replacement": true}, pass.stateDependencies[basetypes.StableEdgeSignature(final)])
			}
		})
	}
}

// TestOriginHorizonErrors propagates backend and budget failures instead of accepting missing evidence.
func TestOriginHorizonErrors(t *testing.T) {
	for _, mode := range []string{"file", "budget"} {
		t.Run(mode, func(t *testing.T) {
			sentinel := errors.New("horizon authority unavailable")
			final, extracted := stateTestCall("consume", "Body", 10), stateTestCall("body", "Response", 4)
			pass := materializer{graph: originReadFailure{ContextGraphWriter: graph_memory.New(), mode: mode, err: sentinel}, used: map[string]int{}, files: map[string][]*basetypes.Node{}}
			if mode == "budget" {
				pass.policy.Admit = func(string) error { return sentinel }
				mutation := stateTestCall("mutate", "Response", 6)
				mutation.Meta[basetypes.MetaCallReceiverValues] = []string{"response"}
				pass.indexReceiverState([]Invocation{{Call: mutation}})
			}
			known, err := pass.originHorizonUnchanged(t.Context(), final, extracted, "response")
			require.False(t, known)
			require.ErrorIs(t, err, sentinel)
		})
	}
}
