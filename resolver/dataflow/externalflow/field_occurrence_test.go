package externalflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestFieldRefinementPreservesOtherOccurrences prevents one property model from deleting another read.
func TestFieldRefinementPreservesOtherOccurrences(t *testing.T) {
	graph := graph_memory.New()
	for index, field := range []string{"body", "headers"} {
		edge := &basetypes.Edge{From: "response", To: "value", Kind: basetypes.EdgeValueFlow,
			SourceFile: "flow.kt", Line: 3 + index, SourceCol: 1, Origin: basetypes.OriginASTInferred,
			Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaFieldPath: field,
				basetypes.MetaValueAssumption: basetypes.ValueAssumptionOpaqueField, basetypes.MetaValueProof: basetypes.ValueProofCandidate}}
		require.NoError(t, graph.AddEdgeContext(t.Context(), edge))
	}
	pass := materializer{graph: graph, files: map[string][]*basetypes.Node{}, policy: Policy{
		ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil },
		Admit:            func(string) error { return nil },
	}}
	call := &basetypes.Edge{From: "owner", SourceFile: "flow.kt", Line: 2, SourceCol: 1}
	require.NoError(t, pass.defineField(t.Context(), call, "response", "body", &basetypes.ContentModel{ID: "test.body", Version: 1}))
	incoming, err := graph_store.ReadInEdgesStrict(t.Context(), graph, "value")
	require.NoError(t, err)
	actual := map[string]string{}
	for _, edge := range incoming {
		field, _ := edge.Meta[basetypes.MetaFieldPath].(string)
		proof, _ := edge.Meta[basetypes.MetaValueProof].(string)
		actual[field] = proof
	}
	require.Equal(t, map[string]string{"body": basetypes.ValueProofVerified, "headers": basetypes.ValueProofCandidate}, actual)
}
