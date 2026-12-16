package dataflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// TestReturnBindingSeparatesCallbackProjection preserves the external result independently of callback execution.
func TestReturnBindingSeparatesCallbackProjection(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		for _, marker := range []string{basetypes.MetaOpaqueCallbackInvocation, basetypes.MetaAsyncCallbackInvocation} {
			t.Run(marker+map[bool]string{false: "/forward", true: "/reverse"}[reverse], func(t *testing.T) {
				graph := graph_memory.New()
				closure := basetypes.ToNode{NodeKind: basetypes.KindClosure, Name: "callback", IsResolved: true}.ToNodeID()
				external := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "WalkDir"}.ToNodeID()
				meta := func(target string) map[string]any {
					return map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "walk", basetypes.MetaOccurrenceID: "walk:0", basetypes.MetaCalleeTarget: target, basetypes.MetaReturnsToCall: true, basetypes.MetaReturnPosition: 0}
				}
				original := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "owner", To: "err", SourceFile: "main.go", Line: 46, SourceCol: 9, Origin: basetypes.OriginASTInferred, Meta: meta(external)}
				projected := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: closure, To: "err", SourceFile: "main.go", Line: 46, SourceCol: 9, Origin: basetypes.OriginASTInferred, Meta: meta(closure)}
				projected.Meta[marker] = true
				call := &basetypes.Edge{Kind: basetypes.EdgeCalls, From: "owner", To: closure, SourceFile: "main.go", Line: 46, SourceCol: 9, Meta: map[string]any{marker: true}}
				want := []*basetypes.Edge{graphcopy.CloneEdge(original), graphcopy.CloneEdge(projected)}
				edges := []*basetypes.Edge{original, projected, call}
				if reverse {
					edges[0], edges[1] = edges[1], edges[0]
				}
				require.NoError(t, graph.AddBatchContext(t.Context(), nil, edges))
				for range 3 {
					require.NoError(t, MaterializeBindingsWithPolicy(t.Context(), graph, MaterializationPolicy{}))
				}
				results := graph_testutil.InEdges(t, t.Context(), graph, "err")
				require.ElementsMatch(t, want, results)
				require.Equal(t, "owner", original.From)
				require.Equal(t, external, original.Meta[basetypes.MetaCalleeTarget])
				require.Equal(t, closure, projected.Meta[basetypes.MetaCalleeTarget])
			})
		}
	}
}
