package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
)

// TestHTTPPythonAsyncStreamCandidate covers the independent async context-manager path.
func TestHTTPPythonAsyncStreamCandidate(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newHTTPFixtureIndexer(t, store, "python")
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/python-async"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			check := func() {
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				engine, err := traverse.NewEngine(t.Context(), store)
				require.NoError(t, err)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "asyncInput", true), languageBaselineEndpoint(t, nodes, "asyncOut", false), true)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "asyncOtherInput", true), languageBaselineEndpoint(t, nodes, "asyncOtherOut", false), true)
				checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "asyncInput", true), languageBaselineEndpoint(t, nodes, "asyncOtherOut", false))
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "asyncHookInput", true), languageBaselineEndpoint(t, nodes, "asyncHookOut", false), false)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "asyncHooks", true), languageBaselineEndpoint(t, nodes, "asyncHookOut", false), true)
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
