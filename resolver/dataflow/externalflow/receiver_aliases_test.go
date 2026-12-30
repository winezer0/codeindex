package externalflow

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestReceiverPotentialAliasFacts retains uncertain references without changing exact default-state proof.
func TestReceiverPotentialAliasFacts(t *testing.T) {
	for _, name := range []string{"candidate", "multiple objects", "future", "loop", "distinct", "cycle", "foreign", "scope error", "budget", "read error", "cancel", "no policy", "no use", "no value"} {
		t.Run(name, func(t *testing.T) {
			object, other := stateTestNode(t, "object"), stateTestNode(t, "other")
			left, right := stateTestNode(t, "left"), stateTestNode(t, "right")
			use := executionTestCall("owner", "opaque", "consume", 10)
			binding := func(name, target string) *basetypes.Node {
				node := stateTestNode(t, name)
				node.StartLine, node.EndLine, node.EndCol = 2, 2, 8
				node.Meta = map[string]any{basetypes.MetaCallerCallable: use.From, basetypes.MetaValueAccess: basetypes.ValueAccessBind,
					basetypes.MetaValueBindingTarget: target, basetypes.MetaMemoryLocation: object.ID,
					basetypes.MetaCandidate: true, basetypes.MetaValueProof: basetypes.ValueProofCandidate}
				return node
			}
			first, second := binding("first binding", left.ID), binding("second binding", right.ID)
			pass := materializer{graph: graph_memory.New(), used: map[string]int{}, files: map[string][]*basetypes.Node{"state.go": {first, second}},
				policy: Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }}}
			sentinel := errors.New("alias facts unavailable")
			ctx := t.Context()
			want := true
			var wantError error
			value := left.ID
			switch name {
			case "multiple objects":
				first.Meta[basetypes.MetaMemoryLocation] = other.ID
				first.Meta[basetypes.MetaValuePossibleObjects] = []string{object.ID, other.ID}
			case "future":
				first.StartLine = 20
				want = false
			case "loop":
				first.StartLine = 20
				first.Meta[basetypes.MetaLoopDepth] = 1
			case "distinct":
				first.Meta[basetypes.MetaMemoryLocation] = other.ID
				want = false
			case "cycle":
				first.Meta[basetypes.MetaMemoryLocation] = right.ID
				second.Meta[basetypes.MetaMemoryLocation] = left.ID
			case "foreign":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, nil }
				want = false
			case "scope error":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
				wantError = sentinel
			case "budget":
				pass.policy.Admit = func(string) error { return sentinel }
				wantError = sentinel
			case "read error":
				pass.files = nil
				pass.graph = originReadFailure{ContextGraphWriter: pass.graph, mode: "file", err: sentinel}
				wantError = sentinel
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				wantError = context.Canceled
			case "no policy":
				pass.policy.ValuesMatchOwner = nil
				want = false
			case "no use":
				use = nil
				want = false
			case "no value":
				value = ""
				want = false
			}
			aliases, err := pass.receiverAliasValues(ctx, use, value)
			if wantError != nil {
				require.ErrorIs(t, err, wantError)
				return
			}
			require.NoError(t, err)
			require.Equal(t, want, slices.Contains(aliases, right.ID))
			if !want || name == "cycle" {
				return
			}
			_, found, exact, err := pass.receiverObject(ctx, use, left.ID)
			require.NoError(t, err)
			require.True(t, found)
			require.False(t, exact, "possible mutation dependencies cannot prove default state")
		})
	}
}
