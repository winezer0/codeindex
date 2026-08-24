//go:build lsp_integration

package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestIndexCrossFileJavaCommandFixtureWithLSP attempts Java semantic enrichment through jdtls.
func TestIndexCrossFileJavaCommandFixtureWithLSP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping LSP cross-file fixture in short mode")
	}
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	cfg := indexer.DefaultConfig()
	cfg.EnableLSP = true
	cfg.EnableSCIP = false
	cfg.EnableTSTypes = false
	cfg.DisableSemanticEnrichment = false
	cfg.CrashIsolation = false

	graph := graph_memory.New()
	idx, err := indexer.New(graph, registry, cfg, zap.NewNop())
	require.NoError(t, err)
	defer idx.Close()

	result, err := idx.IndexCtx(t.Context(), crossFileFixturePath(t))
	require.NoError(t, err)
	t.Logf("LSP-enabled index: files=%d nodes=%d edges=%d", result.FileCount, result.NodeCount, result.EdgeCount)

	lspEdges := 0
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge != nil && edge.Origin == basetypes.OriginLSPResolved {
			lspEdges++
			t.Logf("LSP edge: %s -> %s", edge.From, edge.To)
		}
	}
	t.Logf("LSP-resolved edges: %d", lspEdges)
}
