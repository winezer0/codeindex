package graph_sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/storetest"
)

func TestSQLiteStoreConformance(t *testing.T) {
	storetest.RunConformance(t, func(t *testing.T) graph_store.Store {
		dir := t.TempDir()
		s, err := graph_sqlite.Open(filepath.Join(dir, "test.sqlite"))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}
