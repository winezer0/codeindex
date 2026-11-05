package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestFasthttpOutputModel requires actual independent response writes without URL content shortcuts.
func TestFasthttpOutputModel(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			options := pipeline.FullValueFlowOptions()
			cfg := DefaultConfig()
			cfg.ParserOptions = options
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(options)
			idx, err := indexer.New(store, registry, cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/fasthttp"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			edges := graph_testutil.AllEdges(t, t.Context(), store)
			nodes := graph_testutil.AllNodes(t, t.Context(), store)
			var outputs []*basetypes.Edge
			var clientBody *basetypes.Edge
			for _, edge := range edges {
				if edge.Meta[basetypes.MetaContentModel] == "go.fasthttp.response-output" {
					outputs = append(outputs, edge)
				}
				if edge.Kind == basetypes.EdgeCalls && basetypes.ToNodeFromID(edge.To).Name == "Do" {
					require.Equal(t, "github.com/valyala/fasthttp", basetypes.ToNodeFromID(edge.To).PkgName, "%s:%d %v", edge.SourceFile, edge.Line, edge.Meta)
				}
				if edge.Kind == basetypes.EdgeReturnsTo && edge.Meta[basetypes.MetaContentModel] == "go.fasthttp.client-body" {
					clientBody = edge
				}
			}
			require.Len(t, outputs, 1)
			require.Equal(t, basetypes.ValueProofCandidate, outputs[0].Meta[basetypes.MetaValueProof])
			require.Equal(t, basetypes.ContentExtentPartial, outputs[0].Meta[basetypes.MetaContentExtent])
			require.NotNil(t, clientBody)
			require.Equal(t, 1, basetypes.DataflowFactFromEdge(clientBody).ReturnIndex)
			checkFasthttpOutputQueries(t, store, nodes)
			require.NoError(t, idx.Close())
			store = reopen()
			require.ElementsMatch(t, nodes, graph_testutil.AllNodes(t, t.Context(), store))
			require.ElementsMatch(t, edges, graph_testutil.AllEdges(t, t.Context(), store))
			checkFasthttpOutputQueries(t, store, nodes)
		})
	}
}

// checkFasthttpOutputQueries checks both persisted and freshly materialized response paths.
func checkFasthttpOutputQueries(t *testing.T, store graph_store.Store, nodes []*basetypes.Node) {
	t.Helper()
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "zeroInput", true), languageBaselineEndpoint(t, nodes, "zeroBody", false), false)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "customInput", true), languageBaselineEndpoint(t, nodes, "customOut", false), true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "priorInput", true), languageBaselineEndpoint(t, nodes, "priorOut", false), true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "reusePriorInput", true), languageBaselineEndpoint(t, nodes, "reuseFirstOut", false), true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "reusePriorInput", true), languageBaselineEndpoint(t, nodes, "reuseSecondOut", false), true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "reuseFirstInput", true), languageBaselineEndpoint(t, nodes, "reuseFirstOut", false), true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "reuseSecondInput", true), languageBaselineEndpoint(t, nodes, "reuseSecondOut", false), true)
	checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "reuseSecondInput", true), languageBaselineEndpoint(t, nodes, "reuseFirstOut", false))
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "pairFirstInput", true), languageBaselineEndpoint(t, nodes, "pairFirstOut", false), true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "pairSecondInput", true), languageBaselineEndpoint(t, nodes, "pairSecondOut", false), true)
	checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "pairFirstInput", true), languageBaselineEndpoint(t, nodes, "pairSecondOut", false))
	checkHTTPNoVerifiedPath(t, engine, languageBaselineEndpoint(t, nodes, "pairSecondInput", true), languageBaselineEndpoint(t, nodes, "pairFirstOut", false))
	for _, prefix := range []string{"getPrior", "clientPrior", "nilShadow"} {
		checkHTTPProofPair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), languageBaselineEndpoint(t, nodes, prefix+"Out", false), httpPairExpectation{reachable: true, proof: basetypes.ValueProofVerified})
	}
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "unexecutedInput", true), languageBaselineEndpoint(t, nodes, "unexecutedOut", false), false)
	// This records current graph reachability; no explicit pool-reset model is asserted here.
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "poolInput", true), languageBaselineEndpoint(t, nodes, "poolOut", false), false)
}
