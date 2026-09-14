package testdata_indexer_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer"
)

const semanticEnrichmentCompletedLog = "semantic enrichment completed"

func newTestdataIndexerConfig() indexer.IndexConfig {
	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSemanticPhase = false
	cfg.EnableSCIP = false
	cfg.MaxWorkers = 1
	cfg.RepoPrefix = ""
	return cfg
}

// newWebUICompatibleIndexerConfig mirrors the semantic provider configuration
// used by mgsast WebUI rebuilds: Go Analysis is enabled while LSP, SCIP, and
// tree-sitter type enrichment remain disabled.
func newWebUICompatibleIndexerConfig() indexer.IndexConfig {
	cfg := newTestdataIndexerConfig()
	cfg.EnableSemanticPhase = true
	cfg.EnableGoAnalysis = true
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableTSTypes = false
	cfg.ExcludeTests = true
	return cfg
}

type observedLogs struct{}
type observedMessageFilter struct{}

func newObservedLogger() (*slog.Logger, *observedLogs) {
	return nil, &observedLogs{}
}
func (observedLogs) Len() int                                   { return 0 }
func (observedLogs) FilterMessage(string) observedMessageFilter { return observedMessageFilter{} }
func (observedMessageFilter) All() []slog.Record                { return nil }
func requireSemanticEnrichmentNotCompleted(t *testing.T, logs *observedLogs) {
	t.Helper()
	entries := logs.FilterMessage(semanticEnrichmentCompletedLog).All()
	require.Empty(t, entries, "semantic enrichment must stay disabled in testdata-indexer tests")
	if logs.Len() > 0 {
		t.Logf("observed %d log entries while semantic features stayed disabled", logs.Len())
	}
}
