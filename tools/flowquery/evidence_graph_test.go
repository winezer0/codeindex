package flowquery

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestMaterializeEvidencePreservesOccurrences checks pointer-based deduplication and detached catalog IDs.
func TestMaterializeEvidencePreservesOccurrences(t *testing.T) {
	store := graph_memory.New()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindVariable}, {ID: "sink", Kind: basetypes.KindFunction},
	}, nil))
	first := toolscontract.EdgeInfo{From: "source", To: "sink", Kind: basetypes.EdgeArgOf,
		SourceFile: "main.go", Line: 12, SourceCol: 4, ArgIndex: 1, HasArgIndex: true, CallSiteID: "call-one",
		Meta: map[string]any{basetypes.MetaArgIndex: 1}, Origin: basetypes.OriginASTResolved}
	second := toolscontract.CloneEdgeInfo(first)
	second.SourceCol, second.ArgIndex, second.CallSiteID = 15, 2, "call-two"
	second.Meta[basetypes.MetaArgIndex] = 2
	evidence := toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{
		{NodeIDs: []string{"source", "sink"}, Edges: []toolscontract.EdgeInfo{first}},
		{NodeIDs: []string{"source", "sink"}, Edges: []toolscontract.EdgeInfo{first, second}},
	}}
	service := &Service{store: store}
	require.NoError(t, service.materializeEvidence(t.Context(), &evidence, nil))
	require.Len(t, evidence.Nodes, 2)
	require.Len(t, evidence.Edges, 2, "same endpoints at distinct call sites or slots must remain distinct")
	want := map[string]toolscontract.EdgeInfo{"call-one": first, "call-two": second}
	for _, edge := range evidence.Edges {
		require.NotEmpty(t, edge.ID)
		edge.ID = ""
		require.Equal(t, want[edge.CallSiteID], edge)
	}
	require.Equal(t, first, evidence.Paths[0].Edges[0], "assigning catalog IDs must not mutate path DTOs")
	require.Equal(t, []toolscontract.EdgeInfo{first, second}, evidence.Paths[1].Edges)
}
