package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// checkNativeUnknownWritableGap requires located uncertainty to survive both backends and reopening.
func checkNativeUnknownWritableGap(t *testing.T, nodes []*basetypes.Node, engine *traverse.Engine) {
	t.Helper()
	var owner *basetypes.Node
	for _, node := range nodes {
		if node.Name == "unknown_native" && basetypes.IsCallableNodeKind(node.Kind) {
			owner = node
		}
	}
	require.NotNil(t, owner)
	require.Empty(t, owner.Meta[basetypes.MetaValueFlowDiagnostics], "completed index must not retain verbose diagnostics")
	require.Contains(t, basetypes.ValueFlowGapCodes(owner), basetypes.GapValueDefinitionMissing)
	source := languageBaselineEndpoint(t, nodes, "unknownNativeInput", true)
	target := languageBaselineEndpoint(t, nodes, "unknownNativeOut", false)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		var found bool
		for _, gap := range result.Gaps {
			found = found || gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic == nil && gap.BreakpointNodeID != ""
		}
		require.True(t, found, "query must expose unknown writable target in direction %v", direction)
	}
}
