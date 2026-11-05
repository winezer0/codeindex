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

// TestHTTPAxiosInterceptorCandidate is a core low-miss and isolation gate retained in short mode.
func TestHTTPAxiosInterceptorCandidate(t *testing.T) {
	for _, language := range []string{"javascript", "typescript"} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(language+"/"+backend, func(t *testing.T) {
				store, reopen := callableParameterStore(t, backend)
				idx := newHTTPFixtureIndexer(t, store, language)
				indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/"+language+"-axios-variants"))
				require.NoError(t, err)
				require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
				check := func() {
					nodes := graph_testutil.AllNodes(t, t.Context(), store)
					engine, err := traverse.NewEngine(t.Context(), store)
					require.NoError(t, err)
					for _, source := range []string{"interceptInput", "replacement"} {
						checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, source, true), languageBaselineEndpoint(t, nodes, "interceptOut", false), true)
						checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, source, true), languageBaselineEndpoint(t, nodes, "aliasOut", false), true)
						checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, source, true), languageBaselineEndpoint(t, nodes, "selectedOut", false), true)
						checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, source, true), languageBaselineEndpoint(t, nodes, "timedAfterOut", false), true)
					}
					for _, target := range []string{"earlyOut", "otherOut", "timedBeforeOut"} {
						checkHTTPInterceptorIsolation(t, engine, languageBaselineEndpoint(t, nodes, "replacement", true), languageBaselineEndpoint(t, nodes, target, false))
					}
					checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "loopReplacement", true), languageBaselineEndpoint(t, nodes, "loopOut", false), true)
				}
				check()
				require.NoError(t, idx.Close())
				store = reopen()
				check()
			})
		}
	}
}

// checkHTTPInterceptorIsolation rejects unrelated paths without hiding missing value evidence.
func checkHTTPInterceptorIsolation(t *testing.T, engine *traverse.Engine, source, target *basetypes.Node) {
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
		require.Empty(t, result.Paths)
		found := false
		for _, gap := range result.Gaps {
			found = found || gap.Code == basetypes.GapValueDefinitionMissing
		}
		require.True(t, found, "%s: missing unproven transition evidence", direction)
	}
}
