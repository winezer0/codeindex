package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
)

// TestHTTPJavaScriptAxiosConsumers is a core low-miss gate and remains enabled in short mode.
func TestHTTPJavaScriptAxiosConsumers(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newHTTPFixtureIndexer(t, store, "javascript")
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/javascript-axios-consumers"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			check := func() {
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				engine, err := traverse.NewEngine(t.Context(), store)
				require.NoError(t, err)
				input := languageBaselineEndpoint(t, nodes, "thenInput", true)
				checkHTTPLanguagePair(t, engine, input, languageBaselineEndpoint(t, nodes, "thenOut", false), true)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "chainInput", true), languageBaselineEndpoint(t, nodes, "chainOut", false), true)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "tripleInput", true), languageBaselineEndpoint(t, nodes, "tripleOut", false), true)
				checkHTTPFetchCallbackChain(t, store, engine, languageBaselineEndpoint(t, nodes, "fetchChainOut", false))
				checkHTTPFetchReturnChain(t, store, engine, languageBaselineEndpoint(t, nodes, "fetchAcrossOut", false), "fetchForward")
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "fetchAcrossInput", true), languageBaselineEndpoint(t, nodes, "fetchAcrossOut", false), false)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "fetchChainInput", true), languageBaselineEndpoint(t, nodes, "fetchChainOut", false), false)
				checkHTTPNoVerifiedPath(t, engine, input, languageBaselineEndpoint(t, nodes, "otherThenOut", false))
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
