package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestLocalCaptureFrames preserves invocation identity and the shared context-depth limit.
func TestLocalCaptureFrames(t *testing.T) {
	edge := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: "value", To: "closure", Meta: map[string]any{
		basetypes.MetaCallableCaptureInvocation: true, basetypes.MetaCallerCallable: "owner",
		basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}}
	frames := transitionCaptureFrames(nil, edge, false, "owner", Policy{})
	require.Len(t, frames, 1)
	require.Empty(t, transitionCaptureFrames(frames, edge, true, "owner", Policy{}))
	for _, key := range []string{basetypes.MetaCallerCallable, basetypes.MetaCallSiteID, basetypes.MetaOccurrenceID} {
		t.Run(key, func(t *testing.T) {
			changed := *edge
			changed.Meta = map[string]any{basetypes.MetaCallableCaptureInvocation: true, basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}
			changed.Meta[key] = "other"
			require.Equal(t, frames, transitionCaptureFrames(frames, &changed, true, "owner", Policy{}))
			_, gaps := filterTaintBindingEdgesWithEvidence(pathState{callFrames: frames}, []*basetypes.Edge{&changed}, true, Policy{}, false)
			require.Equal(t, gapCallSiteConflict, gaps[0].Code)
		})
	}
	policy := Policy{}
	policy.Budget.MaxContextDepth = 1
	require.True(t, exceedsValueContextBudget(pathState{callFrames: frames}, edge, false, policy))
	require.False(t, exceedsValueContextBudget(pathState{callFrames: frames}, edge, true, policy))
	require.Equal(t, frames, transitionCaptureFrames(frames, nil, false, "owner", Policy{}))
}

// TestCreatorInvocationFrames retains both invocation arguments and the exact captured environment.
func TestCreatorInvocationFrames(t *testing.T) {
	creator := basetypes.CallableCreator{Caller: "owner", Callee: "factory", CallSite: "create", Occurrence: "create:0"}
	result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "closure", To: "out", Meta: map[string]any{
		basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}}
	creator.Apply(result)
	factory := creatorCallFrame(creator)
	require.True(t, factory.matchesReturn(result, basetypes.DataflowFactFromEdge(result)))
	state := pathState{source: taintSourceBinding{ID: "input", CarrierID: "input"}, callFrames: []taintCallFrame{factory}}
	accepted, gaps := filterTaintBindingEdgesWithEvidence(state, []*basetypes.Edge{result}, false, Policy{Profile: basetypes.FlowTaint}, false)
	require.Equal(t, []*basetypes.Edge{result}, accepted)
	require.Empty(t, gaps)
	reverse, ok := reverseCallFrameFromReturn(result, basetypes.DataflowFactFromEdge(result))
	require.True(t, ok)
	require.Equal(t, creator, reverse.Creator)
	argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, To: "parameter", Meta: map[string]any{
		basetypes.MetaCallerCallable: "owner", basetypes.MetaCalleeTarget: "factory", basetypes.MetaCallSiteID: "create", basetypes.MetaOccurrenceID: "create:0"}}
	require.True(t, reverse.matchesArgument(argument, basetypes.DataflowFactFromEdge(argument)))
	argument.Meta[basetypes.MetaCalleeTarget] = "closure"
	argument.Meta[basetypes.MetaCallSiteID] = "invoke"
	argument.Meta[basetypes.MetaOccurrenceID] = "invoke:0"
	require.True(t, reverse.matchesArgument(argument, basetypes.DataflowFactFromEdge(argument)))
	for _, key := range []string{basetypes.MetaCallableCreatorCaller, basetypes.MetaCallableCreatorCallee, basetypes.MetaCallableCreatorCallSite, basetypes.MetaCallableCreatorOccurrence} {
		t.Run(key, func(t *testing.T) {
			edge := *result
			edge.Meta = map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}
			creator.Apply(&edge)
			edge.Meta[key] = "other"
			require.False(t, factory.matchesReturn(&edge, basetypes.DataflowFactFromEdge(&edge)))
			accepted, gaps := filterTaintBindingEdgesWithEvidence(state, []*basetypes.Edge{&edge}, false, Policy{Profile: basetypes.FlowTaint}, false)
			require.Empty(t, accepted)
			require.Equal(t, []bindingGap{{Code: gapCallSiteConflict, Edge: &edge}}, gaps)
		})
	}
	require.False(t, factory.matchesCreatorReturn(nil))
	require.False(t, factory.matchesCreatorReturn(argument))
	other := reverse
	other.Creator.CallSite = "other"
	require.NotEqual(t, taintStateIdentity("node", []taintCallFrame{reverse}, basetypes.FrameworkBinding{}), taintStateIdentity("node", []taintCallFrame{other}, basetypes.FrameworkBinding{}))
}

// TestCreatorKeepsInvocationReturnSlots prevents creator metadata from bypassing ordinary slot checks.
func TestCreatorKeepsInvocationReturnSlots(t *testing.T) {
	creator := basetypes.CallableCreator{Caller: "owner", Callee: "factory", CallSite: "create", Occurrence: "create:0"}
	frame := taintCallFrame{Caller: "owner", HasCaller: true, Callee: "closure", CallSiteID: "invoke", OccurrenceID: "invoke:0", ReturnSlots: []int{1}}
	for _, test := range []struct {
		name string
		slot any
		want bool
	}{
		{"missing slot", nil, false}, {"other slot", 2, false}, {"matching slot", 1, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "closure", Meta: map[string]any{
				basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}}
			creator.Apply(edge)
			if test.slot != nil {
				edge.Meta[basetypes.MetaReturnPosition] = test.slot
			}
			require.Equal(t, test.want, frame.matchesReturn(edge, basetypes.DataflowFactFromEdge(edge)))
		})
	}
}
