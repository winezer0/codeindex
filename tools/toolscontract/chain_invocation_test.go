package toolscontract

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/parser/basetypes"
)

// TestInvocationTransitionSharesConservativeSemantics checks the one authority used by projection and coverage.
func TestInvocationTransitionSharesConservativeSemantics(t *testing.T) {
	for _, test := range []struct {
		name string
		kind basetypes.EdgeKind
		meta map[string]any
		want chainfuncsflow.Transition
	}{
		{"ordinary", basetypes.EdgeCalls, nil, chainfuncsflow.TransitionCall},
		{"callback-unproven", basetypes.EdgeCalls, map[string]any{basetypes.MetaQueryCallbackContext: true}, ""},
		{"callback-false", basetypes.EdgeCalls, map[string]any{basetypes.MetaQueryCallbackContext: false}, chainfuncsflow.TransitionCall},
		{"callback-malformed", basetypes.EdgeCalls, map[string]any{basetypes.MetaAsyncCallbackInvocation: "unknown"}, ""},
		{"await", basetypes.EdgeCalls, map[string]any{basetypes.MetaCallResultAwaited: true}, chainfuncsflow.TransitionAwait},
		{"not-awaited", basetypes.EdgeCalls, map[string]any{basetypes.MetaCallResultAwaited: false}, chainfuncsflow.TransitionCall},
		{"malformed-await", basetypes.EdgeCalls, map[string]any{basetypes.MetaCallResultAwaited: "true"}, ""},
		{"await-spawn-conflict", basetypes.EdgeSpawns, map[string]any{basetypes.MetaCallResultAwaited: true, basetypes.MetaMode: basetypes.MetaModeGoroutine}, ""},
		{"await-usage-conflict", basetypes.EdgeCalls, map[string]any{basetypes.MetaCallResultAwaited: true, basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine}, ""},
		{"unknown-mode", basetypes.EdgeCalls, map[string]any{basetypes.MetaMode: "promise"}, ""},
		{"not-invocation", basetypes.EdgeReads, nil, ""},
		{"usage", basetypes.EdgeCalls, map[string]any{basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine}, chainfuncsflow.TransitionSpawn},
		{"both", basetypes.EdgeCalls, map[string]any{basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine, basetypes.MetaMode: basetypes.MetaModeGoroutine}, chainfuncsflow.TransitionSpawn},
		{"mode-conflict", basetypes.EdgeCalls, map[string]any{basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine, basetypes.MetaMode: "other"}, ""},
		{"mode-without-usage", basetypes.EdgeCalls, map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}, ""},
		{"spawn", basetypes.EdgeSpawns, map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}, chainfuncsflow.TransitionSpawn},
		{"spawn-both", basetypes.EdgeSpawns, map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine, basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine}, chainfuncsflow.TransitionSpawn},
		{"spawn-unknown", basetypes.EdgeSpawns, nil, ""},
		{"spawn-conflict", basetypes.EdgeSpawns, map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine, basetypes.MetaReturnUsage: basetypes.ReturnUsageDiscarded}, ""},
		{"malformed-mode", basetypes.EdgeSpawns, map[string]any{basetypes.MetaMode: 3}, ""},
		{"malformed-usage", basetypes.EdgeCalls, map[string]any{basetypes.MetaReturnUsage: 3}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := EdgeInfo{Kind: test.kind, Meta: test.meta}
			require.Equal(t, test.want, edge.InvocationTransition())
			require.Equal(t, test.want == chainfuncsflow.TransitionSpawn, (GraphPath{Edges: []EdgeInfo{edge}}).HasAsyncInvocation())
		})
	}
	require.False(t, (GraphPath{}).HasAsyncInvocation())
}

// TestCallableExecutionTransition refuses to enter deferred bodies without await or scheduling proof.
func TestCallableExecutionTransition(t *testing.T) {
	for _, test := range []struct {
		name string
		mode any
		want chainfuncsflow.Transition
	}{
		{"eager", basetypes.CallableAsyncEager, chainfuncsflow.TransitionAsyncCall},
		{"deferred", basetypes.CallableAsyncDeferred, ""},
		{"coroutine-unproven", basetypes.CallableAsyncUnproven, ""},
		{"unknown", "future", ""},
		{"invalid", 1, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			meta := map[string]any{basetypes.MetaCallableExecution: test.mode}
			require.Equal(t, test.want, (EdgeInfo{Kind: basetypes.EdgeCalls}).InvocationTransitionForCallable(meta))
			require.Equal(t, chainfuncsflow.TransitionAwait, (EdgeInfo{Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCallResultAwaited: true}}).InvocationTransitionForCallable(meta))
		})
	}
	require.Equal(t, chainfuncsflow.TransitionCall, (EdgeInfo{Kind: basetypes.EdgeCalls}).InvocationTransitionForCallable(nil))
}

// TestPathCoverageRelationsKeepsOccurrenceAndStrength separates evidence provenance without merging source sites.
func TestPathCoverageRelationsKeepsOccurrenceAndStrength(t *testing.T) {
	left := EdgeInfo{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 3, SourceCol: 4, Origin: basetypes.OriginASTResolved, ResolutionState: "resolved"}
	right := left
	right.Origin = basetypes.OriginASTInferred
	right.ResolutionState = "potential"
	got := PathCoverageRelations(GraphPath{Edges: []EdgeInfo{left, right}})
	require.Equal(t, got[0].Identity, got[1].Identity)
	require.Equal(t, basetypes.OriginASTResolved, got[0].Origin)
	require.Equal(t, "resolved", got[0].State)
	require.Equal(t, basetypes.OriginASTInferred, got[1].Origin)
	require.Equal(t, "potential", got[1].State)
	right.SourceCol++
	require.NotEqual(t, got[0].Identity, PathCoverageRelations(GraphPath{Edges: []EdgeInfo{right}})[0].Identity)
}
