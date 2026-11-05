package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestOverlayCompletenessSurvivesReaderComposition retains real paths and producer losses independently.
func TestOverlayCompletenessSurvivesReaderComposition(t *testing.T) {
	base := graph_memory.New()
	require.NoError(t, base.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "input", Kind: basetypes.KindLocal}, {ID: "output", Kind: basetypes.KindLocal}},
		[]*basetypes.Edge{{From: "input", To: "output", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved}}))
	facts := EnrichedFactSet{GapCodes: []string{"producer_incomplete", "producer_incomplete"}}
	view, err := NewGraphViewWithFacts(base, facts)
	require.NoError(t, err)
	facts.GapCodes[0] = "mutated"
	engine, err := NewEngine(t.Context(), view.ContextReader())
	require.NoError(t, err)
	for _, profile := range []basetypes.FlowProfile{basetypes.FlowData, basetypes.FlowTaint} {
		t.Run(string(profile), func(t *testing.T) {
			result, err := engine.QueryContext(t.Context(), QueryRequest{Starts: []string{"input"}, Targets: []string{"output"}, Policy: Policy{Profile: profile}})
			require.NoError(t, err)
			require.NotEmpty(t, result.Paths)
			require.Len(t, result.Gaps, 1)
			require.Equal(t, "producer_incomplete", result.Gaps[0].Code)
		})
	}
}
