package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// TestHTTPPythonCustomAndStreamCandidates keeps configurable clients and streams conservative.
func TestHTTPPythonCustomAndStreamCandidates(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newHTTPFixtureIndexer(t, store, "python")
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/python-variants"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			check := func() {
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				var aliasGap bool
				for _, node := range nodes {
					if node.Name == "response" && node.StartLine == 16 {
						for _, code := range basetypes.ValueFlowGapCodes(node) {
							aliasGap = aliasGap || code == basetypes.GapValueDefinitionMissing
						}
					}
				}
				require.True(t, aliasGap, "context-manager alias must retain its own located gap")
				engine, err := traverse.NewEngine(t.Context(), store)
				require.NoError(t, err)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "httpxHookInput", true), languageBaselineEndpoint(t, nodes, "httpxHookOut", false), false)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "httpxStreamInput", true), languageBaselineEndpoint(t, nodes, "httpxStreamOut", false), true)
				checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "httpxClosedInput", true), languageBaselineEndpoint(t, nodes, "httpxClosedOut", false))
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "hooks", true), languageBaselineEndpoint(t, nodes, "httpxHookOut", false), true)
				for _, target := range []string{"tupleFirstOut", "tupleSecondOut"} {
					checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "tupleInput", true), languageBaselineEndpoint(t, nodes, target, false), true)
				}
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "indexInput", true), languageBaselineEndpoint(t, nodes, "indexOut", false), true)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "indexInput", true), languageBaselineEndpoint(t, nodes, "before", false), false)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "branchInput", true), languageBaselineEndpoint(t, nodes, "branchOut", false), true)
				for _, pair := range [][2]string{{"indexOld", "indexOut"}, {"branchOld", "branchOut"}} {
					old := languageBaselineEndpoint(t, nodes, pair[0], true)
					out := languageBaselineEndpoint(t, nodes, pair[1], false)
					for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
						starts, targets := []string{old.ID}, []string{out.ID}
						if direction == querypolicy.DirectionReverse {
							starts, targets = targets, starts
						}
						result, err := engine.QueryContext(t.Context(), graphquery.QueryRequest{Starts: starts, Targets: targets, Direction: direction,
							Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: old.ScopeID}}})
						require.NoError(t, err)
						require.False(t, result.Truncated)
						require.NotEmpty(t, result.Paths, "conditional or weak write must preserve old content")
					}
				}
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "attributeInput", true), languageBaselineEndpoint(t, nodes, "attributeOut", false), true)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "attributeInput", true), languageBaselineEndpoint(t, nodes, "attributeBefore", false), false)
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
