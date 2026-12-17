package indexer_test

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestFullValueFlowDiagnosticLogLevels preserves facts, paths and gaps when tracing is enabled.
func TestFullValueFlowDiagnosticLogLevels(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping paired real-source full-flow index builds in short mode")
	}
	root, err := testfixture.Path("others/full-value-flow/go")
	require.NoError(t, err)
	var baselineNodes []*basetypes.Node
	var baselineEdges []*basetypes.Edge
	var baselineResult graphquery.QueryResult
	var baselineIndex *indexer.IndexResult
	for _, level := range []slog.Level{slog.LevelInfo, slog.LevelDebug} {
		t.Run(level.String(), func(t *testing.T) {
			var output bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: level}))
			store := routeRegistrationStore(t, "memory")
			options := pipeline.FullValueFlowOptions()
			cfg := DefaultConfig()
			cfg.ParserOptions = options
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(options)
			idx, err := indexer.New(store, registry, cfg, logger)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			nodes := graph_testutil.AllNodes(t, t.Context(), store)
			edges := graph_testutil.AllEdges(t, t.Context(), store)
			require.Empty(t, persistedValueFlowDiagnostics(t, nodes))
			require.NotEmpty(t, persistedValueFlowGapCodes(t, nodes))
			source := languageBaselineEndpoint(t, nodes, "field_sameInput", true)
			target := languageBaselineEndpoint(t, nodes, "field_sameOut", false)
			engine, err := traverse.NewEngine(t.Context(), store)
			require.NoError(t, err)
			result, err := engine.QueryContext(t.Context(), graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true}})
			require.NoError(t, err)
			require.NotEmpty(t, result.Paths)
			require.Equal(t, level == slog.LevelDebug, bytes.Contains(output.Bytes(), []byte("indexer extraction diagnostic")))
			if baselineIndex == nil {
				baselineNodes, baselineEdges, baselineResult, baselineIndex = nodes, edges, result, indexed
				return
			}
			require.ElementsMatch(t, baselineNodes, nodes)
			require.ElementsMatch(t, baselineEdges, edges)
			// Samples follow concurrent file completion, not a semantic sequence.
			beforeQuality, afterQuality := baselineIndex.Quality, indexed.Quality
			require.ElementsMatch(t, beforeQuality.DiagnosticSamples, afterQuality.DiagnosticSamples)
			beforeQuality.DiagnosticSamples, afterQuality.DiagnosticSamples = nil, nil
			require.Equal(t, beforeQuality, afterQuality)
			require.Equal(t, baselineResult, result)
		})
	}
}
