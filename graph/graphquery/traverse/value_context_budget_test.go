package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestValueContextBudget bounds only invocation pushes and retains explicit rejection evidence.
func TestValueContextBudget(t *testing.T) {
	edge := &basetypes.Edge{From: "source", To: "callee", Kind: basetypes.EdgeArgOf, SourceFile: "flow.go", Line: 2, SourceCol: 3,
		Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaArgIndex: 1}}
	state := pathState{node: "source", callFrames: []taintCallFrame{{}}}
	policy := Policy{Budget: Budget{MaxContextDepth: 1}}
	require.True(t, exceedsValueContextBudget(state, edge, false, policy))
	filtered, gaps := filterTaintBindingEdgesWithEvidence(state, []*basetypes.Edge{edge}, false, policy, false)
	require.Empty(t, filtered)
	require.Equal(t, []bindingGap{{Code: basetypes.GapValueContextBudget, Edge: edge}}, gaps)
	policy.Budget.MaxContextDepth = 2
	require.False(t, exceedsValueContextBudget(state, edge, false, policy))
	policy.Budget.MaxContextDepth = 0
	require.False(t, exceedsValueContextBudget(state, edge, false, policy))
	require.False(t, exceedsValueContextBudget(state, nil, false, policy))
	policy.Budget.MaxContextDepth = 1
	require.False(t, exceedsValueContextBudget(state, edge, true, policy))
	edge.Kind = basetypes.EdgeReturnsTo
	require.True(t, exceedsValueContextBudget(state, edge, true, policy))
	require.False(t, exceedsValueContextBudget(state, edge, false, policy))
	edge.SourceCol, edge.Line = 0, 0
	require.True(t, exceedsValueContextBudget(state, edge, true, policy))
	delete(edge.Meta, basetypes.MetaCallerCallable)
	require.False(t, exceedsValueContextBudget(state, edge, true, policy))
}
