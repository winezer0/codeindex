package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// TestHTTPCurlUnknownModesKeepBodyCandidates covers configurations that cannot prove curl_exec's result mode.
func TestHTTPCurlUnknownModesKeepBodyCandidates(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newHTTPFixtureIndexer(t, store, "php")
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/php-dynamic-modes"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			check := func() {
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				engine, err := traverse.NewEngine(t.Context(), store)
				require.NoError(t, err)
				pairs := [][2]string{
					{"curlDynamicInput", "curlDynamicOut"},
					{"curlConditionalInput", "curlConditionalOut"},
					{"curlDynamicKeyInput", "curlDynamicKeyOut"},
				}
				for _, pair := range pairs {
					checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, pair[0], true), languageBaselineEndpoint(t, nodes, pair[1], false), true)
				}
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlDynamicInput", true), languageBaselineEndpoint(t, nodes, "curlConditionalOut", false), false)
				checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "curlConditionalInput", true), languageBaselineEndpoint(t, nodes, "curlDynamicKeyOut", false), false)

				var execCalls int
				for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
					if edge.Kind != basetypes.EdgeCalls || edge.SourceFile != "clients.php" || basetypes.ToNodeFromID(edge.To).Name != "curl_exec" {
						continue
					}
					execCalls++
					_, known := edge.Meta[basetypes.MetaCallContentMode].(string)
					require.False(t, known, "unproven configuration must not claim a precise curl_exec result mode")
				}
				require.Equal(t, len(pairs), execCalls)
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
