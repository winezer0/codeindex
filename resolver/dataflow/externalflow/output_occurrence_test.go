package externalflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestOutputRefinementPreservesOtherOccurrences protects an unrelated proven write with the same endpoints.
func TestOutputRefinementPreservesOtherOccurrences(t *testing.T) {
	graph := graph_memory.New()
	for _, line := range []int{3, 4} {
		edge := &basetypes.Edge{From: "input", To: "output", Kind: basetypes.EdgeValueFlow, SourceFile: "flow.go", Line: line, SourceCol: 1,
			Meta: map[string]any{basetypes.MetaValueProof: basetypes.ValueProofVerified}}
		if line == 3 {
			edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueOutput
			edge.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
		}
		require.NoError(t, graph.AddEdgeContext(t.Context(), edge))
	}
	pass := materializer{graph: graph, files: map[string][]*basetypes.Node{"flow.go": {}}, policy: Policy{
		ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil },
		Admit:            func(string) error { return nil },
	}}
	invocation := Invocation{Call: &basetypes.Edge{From: "owner"}, Arguments: []*basetypes.Edge{{From: "input", Meta: map[string]any{basetypes.MetaArgIndex: 1}}}}
	output := &basetypes.Node{ID: "output", Kind: basetypes.KindLocal, FilePath: "flow.go", StartLine: 3, StartCol: 1}
	effect := basetypes.ContentEffect{From: basetypes.ContentPort{Kind: basetypes.ContentPortArgument, Position: 1}}
	require.NoError(t, pass.refineOutputEffect(t.Context(), invocation, output, effect, &basetypes.ContentModel{ID: "test.output", Version: 1}))
	incoming, err := graph_store.ReadInEdgesStrict(t.Context(), graph, "output")
	require.NoError(t, err)
	actual := map[int]string{}
	for _, edge := range incoming {
		proof, _ := edge.Meta[basetypes.MetaValueProof].(string)
		actual[edge.Line] = proof
	}
	require.Equal(t, map[int]string{3: basetypes.ValueProofVerified, 4: basetypes.ValueProofVerified}, actual)
}
