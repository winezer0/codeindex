package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// checkHTTPNoVerifiedPath allows bounded false positives without certifying an unrelated object.
func checkHTTPNoVerifiedPath(t *testing.T, engine *traverse.Engine, source, target *basetypes.Node) {
	t.Helper()
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		require.False(t, result.Truncated)
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
		}
		if len(result.Paths) > 0 {
			checkHTTPStateGaps(t, result.Gaps)
		}
	}
}
