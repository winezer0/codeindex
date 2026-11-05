package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCPRSourceOverloadCannotAcquireHTTPModel is a core source/catalog identity gate.
func TestCPRSourceOverloadCannotAcquireHTTPModel(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newHTTPFixtureIndexer(t, store, basetypes.LanguageCpp)
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/cpr-shadow"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			checkCPRSourceOverload(t, store)
			require.NoError(t, idx.Close())
			checkCPRSourceOverload(t, reopen())
		})
	}
}

// checkCPRSourceOverload requires the actual source declaration and rejects any HTTP content model.
func checkCPRSourceOverload(t *testing.T, store graph_store.Store) {
	found := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		require.NotEqual(t, "cpp.cpr.fields", edge.Meta[basetypes.MetaContentModel])
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		node, err := store.GetNodeContext(t.Context(), edge.To)
		require.NoError(t, err)
		if node != nil && node.Name == "Get" {
			found = true
			require.NotEmpty(t, node.FilePath)
			require.Equal(t, 6, node.StartLine)
			require.False(t, basetypes.IsExternalModuleClass(edge.TargetModuleClass))
		}
	}
	require.True(t, found, "source CPR overload was not retained")
}
