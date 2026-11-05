package dataflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestLocalCaptureInvocation isolates ownership, factory instances and required invocation identity.
func TestLocalCaptureInvocation(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*basetypes.Edge, []*basetypes.Edge)
		want   bool
	}{
		{"actual local capture", func(*basetypes.Edge, []*basetypes.Edge) {}, true},
		{"other captured owner", func(_ *basetypes.Edge, edges []*basetypes.Edge) { edges[1].To = "other" }, false},
		{"other closure owner", func(_ *basetypes.Edge, edges []*basetypes.Edge) { edges[0].To = "other" }, false},
		{"missing call site", func(result *basetypes.Edge, _ []*basetypes.Edge) { delete(result.Meta, basetypes.MetaCallSiteID) }, false},
		{"missing occurrence", func(result *basetypes.Edge, _ []*basetypes.Edge) { delete(result.Meta, basetypes.MetaOccurrenceID) }, false},
		{"factory environment", func(result *basetypes.Edge, _ []*basetypes.Edge) {
			basetypes.CallableCreator{Caller: "owner", Callee: "factory", CallSite: "create", Occurrence: "create:0"}.Apply(result)
		}, false},
		{"missing return slot", func(_ *basetypes.Edge, edges []*basetypes.Edge) { delete(edges[2].Meta, basetypes.MetaReturnPosition) }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "closure", To: "out", SourceFile: "main.go", Line: 9, SourceCol: 4,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}}
			edges := []*basetypes.Edge{
				{Kind: basetypes.EdgeMemberOf, From: "closure", To: "owner", Origin: basetypes.OriginASTResolved},
				{Kind: basetypes.EdgeMemberOf, From: "value", To: "owner", Origin: basetypes.OriginASTResolved},
				{Kind: basetypes.EdgeValueFlow, From: "value", To: "closure", Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
			}
			test.change(result, edges)
			require.NoError(t, graph.AddBatchContext(t.Context(), nil, edges))
			require.NoError(t, materializeLocalCaptureInvocation(t.Context(), graph, result))
			require.NoError(t, materializeLocalCaptureInvocation(t.Context(), graph, result))
			var projections []*basetypes.Edge
			for _, edge := range graph_testutil.OutEdges(t, t.Context(), graph, "value") {
				if edge.Meta[basetypes.MetaCallableCaptureInvocation] == true {
					projections = append(projections, edge)
				}
			}
			if !test.want {
				require.Empty(t, projections)
				return
			}
			require.Len(t, projections, 1)
			require.Equal(t, "invoke", projections[0].Meta[basetypes.MetaCallSiteID])
			require.Equal(t, "closure", projections[0].Meta[basetypes.MetaCalleeTarget])
			require.Equal(t, basetypes.ValueProofCandidate, projections[0].Meta[basetypes.MetaValueProof])
			require.NotContains(t, result.Meta, basetypes.MetaCallableCaptureInvocation)
		})
	}
}
