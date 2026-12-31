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

// TestActualCallTargetIgnoresCallbackProjections retains real resolved calls and legacy column matching.
func TestActualCallTargetIgnoresCallbackProjections(t *testing.T) {
	for _, test := range []struct {
		name     string
		column   int
		resolved bool
	}{
		{"unresolved external", 9, false},
		{"resolved external", 9, true},
		{"legacy resolved external", 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			targetFacts := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "WalkDir", IsResolved: test.resolved}
			target := targetFacts.ToNodeID()
			closure := basetypes.ToNode{NodeKind: basetypes.KindClosure, Name: "callback", IsResolved: true}.ToNodeID()
			actual := &basetypes.Edge{Kind: basetypes.EdgeCalls, From: "owner", To: target, SourceFile: "main.go", Line: 46, SourceCol: test.column}
			actual.SetTarget(targetFacts)
			callback := graphcopy.CloneEdge(actual)
			callback.SetTargetID(closure)
			callback.SourceCol = 9
			callback.Meta = map[string]any{basetypes.MetaOpaqueCallbackInvocation: true}
			require.NoError(t, graph.AddBatchContext(t.Context(), nil, []*basetypes.Edge{actual, callback}))
			result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "owner", To: "err", SourceFile: "main.go", Line: 46, SourceCol: 9}
			got, err := findCallTarget(t.Context(), graph, "owner", result, target)
			require.NoError(t, err)
			if test.resolved {
				require.Equal(t, target, got)
			} else {
				require.Empty(t, got)
			}
		})
	}
}
