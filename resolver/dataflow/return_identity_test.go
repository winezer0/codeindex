package dataflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestReturnIdentityUsesOriginalCaller repairs a previously resolved wrong overload and remains idempotent.
func TestReturnIdentityUsesOriginalCaller(t *testing.T) {
	g := graph_memory.New()
	meta := map[string]any{basetypes.MetaReturnsToCall: true, basetypes.MetaCallerCallable: "caller", basetypes.MetaCalleeTarget: "pick"}
	require.NoError(t, g.AddBatchContext(t.Context(), nil, []*basetypes.Edge{
		{From: "caller", To: "right-overload", Kind: basetypes.EdgeCalls, SourceFile: "Caller.java", Line: 7, SourceCol: 30},
		{From: "wrong-overload", To: "result", Kind: basetypes.EdgeReturnsTo, SourceFile: "Caller.java", Line: 7, SourceCol: 30, Meta: meta},
	}))
	for range 2 {
		require.NoError(t, MaterializeParams(t.Context(), g))
		edges := graph_testutil.InEdges(t, t.Context(), g, "result")
		require.Len(t, edges, 1)
		require.Equal(t, "right-overload", edges[0].From)
	}
}

// TestLegacyReturnCandidatesRejectConflicts keeps unknown-column fallback conservative.
func TestLegacyReturnCandidatesRejectConflicts(t *testing.T) {
	first := (basetypes.ToNode{Name: "open", NodeKind: basetypes.KindMethod, TypeName: "A", IsResolved: true}).ToNodeID()
	second := (basetypes.ToNode{Name: "open", NodeKind: basetypes.KindMethod, TypeName: "B", IsResolved: true}).ToNodeID()
	other := (basetypes.ToNode{Name: "close", NodeKind: basetypes.KindMethod, IsResolved: true}).ToNodeID()
	text := (basetypes.ToNode{Name: "open", NodeKind: basetypes.KindFunction}).ToNodeID()
	for _, test := range []struct {
		name    string
		targets []string
		want    string
	}{
		{"same identity", []string{first, first}, first},
		{"different overloads", []string{first, second}, ""},
		{"different names", []string{first, other}, first},
		{"no matching name", []string{other, other}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			// Exercise candidate matching without graph deduplication.
			calls := []*basetypes.Edge{{To: test.targets[0]}, {To: test.targets[1]}}
			require.Equal(t, test.want, uniqueCallTarget(calls, text))
		})
	}
}
