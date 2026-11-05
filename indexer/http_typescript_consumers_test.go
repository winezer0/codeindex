package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
)

// TestHTTPTypeScriptAxiosConsumers is a core low-miss gate and remains enabled in short mode.
func TestHTTPTypeScriptAxiosConsumers(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newHTTPFixtureIndexer(t, store, "typescript")
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/typescript-axios-consumers"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			check := func() {
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				engine, err := traverse.NewEngine(t.Context(), store)
				require.NoError(t, err)
				for _, pair := range [][2]string{{"aliasInput", "aliasOut"}, {"thenInput", "thenOut"}, {"chainInput", "chainOut"}, {"tripleInput", "tripleOut"}} {
					t.Run(pair[0], func(t *testing.T) {
						checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, pair[0], true), languageBaselineEndpoint(t, nodes, pair[1], false), true)
					})
				}
				checkHTTPFetchCallbackChain(t, store, engine, languageBaselineEndpoint(t, nodes, "fetchChainOut", false))
				checkHTTPFetchReturnChain(t, store, engine, languageBaselineEndpoint(t, nodes, "fetchAcrossOut", false), "fetchForward")
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "fetchAcrossInput", true), languageBaselineEndpoint(t, nodes, "fetchAcrossOut", false), false)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "fetchChainInput", true), languageBaselineEndpoint(t, nodes, "fetchChainOut", false), false)
				checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "thenInput", true), languageBaselineEndpoint(t, nodes, "otherThenOut", false))
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
