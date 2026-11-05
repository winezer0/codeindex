package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
)

// TestCAsyncInternalSourceRetained protects sources originating inside a thread callback.
func TestCAsyncInternalSourceRetained(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newHTTPFixtureIndexer(t, store, "c")
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/c-async-source"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			check := func() {
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				engine, err := traverse.NewEngine(t.Context(), store)
				require.NoError(t, err)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "insideSource", false), languageBaselineEndpoint(t, nodes, "insideOut", false), true)
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
