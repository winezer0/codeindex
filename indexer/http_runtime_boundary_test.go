package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestHTTPUnknownRuntime retains Fetch candidates when the host cannot establish a global API identity.
func TestHTTPUnknownRuntime(t *testing.T) {
	for _, language := range []string{"javascript", "typescript"} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(language+"/"+backend, func(t *testing.T) {
				store, reopen := callableParameterStore(t, backend)
				cfg := DefaultConfig()
				cfg.ParserOptions = pipeline.FullValueFlowOptions()
				registry := tsmgr.NewRegistry()
				registry.RegisterAllWithOptions(cfg.ParserOptions)
				idx, err := indexer.New(store, registry, cfg, nil)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, idx.Close()) })
				indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/"+language))
				require.NoError(t, err)
				require.Empty(t, indexed.FailedFiles)
				check := func() {
					nodes := graph_testutil.AllNodes(t, t.Context(), store)
					source := languageBaselineEndpoint(t, nodes, "fetchInput", true)
					target := languageBaselineEndpoint(t, nodes, "fetchOut", false)
					engine, err := traverse.NewEngine(t.Context(), store)
					require.NoError(t, err)
					checkHTTPLanguagePair(t, engine, source, target, true)
					for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
						require.NotEqual(t, language+".fetch.response", edge.Meta[basetypes.MetaContentModel])
					}
				}
				check()
				require.NoError(t, idx.Close())
				store = reopen()
				check()
			})
		}
	}
}
