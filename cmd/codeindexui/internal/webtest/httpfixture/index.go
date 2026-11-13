package httpfixture

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/tsmgr"
)

// NewIndexedWebProvider builds a real SQLite-backed provider for integration tests.
func NewIndexedWebProvider(t *testing.T, root, databaseName string) *graph_sqlite.Store {
	t.Helper()
	config := indexer.DefaultConfig()
	config.EnableLSP = false
	config.EnableSCIP = false
	config.EnableSemanticPhase = false
	return NewIndexedWebProviderWithConfig(t, root, databaseName, config)
}

// NewIndexedWebProviderWithConfig reuses SQLite setup for tests requiring native semantic evidence.
func NewIndexedWebProviderWithConfig(t *testing.T, root, databaseName string, config indexer.IndexConfig) *graph_sqlite.Store {
	t.Helper()
	databasePath := filepath.Join(t.TempDir(), databaseName)
	writer, err := graph_sqlite.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	config.MaxWorkers = 1
	config.CrashIsolation = false
	idx, err := indexer.New(writer, registry, config, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	provider, err := graph_sqlite.OpenReadOnlyValidated(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = provider.Close() })
	return provider
}
