package pathmatch

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestEntryBoundaryGapOwnership prevents an unknown caller from contaminating a known entry path.
func TestEntryBoundaryGapOwnership(t *testing.T) {
	unknown := toolscontract.Gap{ID: "unknown-gap", Code: toolscontract.GapEntrypointUnknown, From: "sink", PrefixNodeIDs: []string{"sink", "unknown"}}
	depth := toolscontract.Gap{ID: "depth-gap", Code: "max_depth", From: "sink", PrefixNodeIDs: []string{"sink", "unknown"}, Truncated: true}
	shared := toolscontract.Gap{ID: "shared-gap", Code: "missing_binding", From: "sink"}
	gaps := []toolscontract.Gap{unknown, depth, shared}
	require.Equal(t, []toolscontract.Gap{shared}, neighborhoodPathGaps(gaps, toolscontract.GraphPath{NodeIDs: []string{"entry", "sink"}}))
	require.Equal(t, gaps, neighborhoodPathGaps(gaps, toolscontract.GraphPath{NodeIDs: []string{"unknown", "sink"}}))
}

// TestEntryBoundaryPolicyIsCallSinkOnly keeps explicit pairs, source-only and value-flow policies independent.
func TestEntryBoundaryPolicyIsCallSinkOnly(t *testing.T) {
	for _, mode := range []rule.RuleMode{rule.ModeCF, rule.ModeTF} {
		for _, sourceSide := range []bool{false, true} {
			query, err := CompileNeighborhood(NeighborhoodRequest{Rule: &rule.Rule{Mode: mode}, SourceSide: sourceSide})
			require.NoError(t, err)
			require.Equal(t, mode == rule.ModeCF && !sourceSide, query.StopAtEntrypoints)
		}
	}
}

// TestEntryBoundaryDiscoveryLossSurvivesMaterialization preserves source-catalog uncertainty with usable paths.
func TestEntryBoundaryDiscoveryLossSurvivesMaterialization(t *testing.T) {
	pair := pairMaterialization()
	input := NeighborhoodMaterialization{Request: NeighborhoodRequest{Rule: pair.Request.Rule, Endpoints: pair.Request.Sinks},
		Result: NeighborhoodResult{FlowNeighborhoodResult: toolscontract.FlowNeighborhoodResult{
			FlowEvidence: pair.Result.FlowEvidence,
			Roots:        []toolscontract.FlowRootResult{{RootID: "sink", State: toolscontract.FlowRootFound}},
		}}}
	input.Result.EntrypointDiscovery = &toolscontract.EntrypointDiscoveryReceipt{Truncated: true}
	result, err := MaterializeNeighborhood(t.Context(), nil, input)
	require.NoError(t, err)
	require.True(t, result.Incomplete)
	require.Len(t, result.Items, 1)
	require.Equal(t, []string{"source", "sink"}, result.Items[0].Path.NodeIDs)
}
