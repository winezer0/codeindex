package testdata_indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer3"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const semanticEnrichmentCompletedLog = "semantic enrichment completed"

func newTestdataIndexerConfig() indexer3.IndexConfig {
	cfg := indexer3.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.DisableSemanticEnrichment = true
	cfg.EnableSCIP = false
	cfg.EnableContracts = false
	cfg.MaxWorkers = 1
	cfg.RepoPrefix = ""
	return cfg
}

func newObservedLogger() (*zap.Logger, *observer.ObservedLogs) {
	core, logs := observer.New(zap.InfoLevel)
	return zap.New(core), logs
}

func requireSemanticEnrichmentNotCompleted(t *testing.T, logs *observer.ObservedLogs) {
	t.Helper()
	entries := logs.FilterMessage(semanticEnrichmentCompletedLog).All()
	require.Empty(t, entries, "semantic enrichment must stay disabled in testdata-indexer tests")
	if logs.Len() > 0 {
		t.Logf("observed %d log entries while semantic features stayed disabled", logs.Len())
	}
}

