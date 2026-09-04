package graph_sqlite

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestSearchSymbolsContextIndexesNodesAndAppliesFilters(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	store.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "repo-a:auth", Kind: basetypes.KindFunction, Name: "Authenticate",
		QualName: "auth.Authenticate", FilePath: "auth.go", Language: "go", RepoPrefix: "repo-a",
	})
	store.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "repo-b:auth", Kind: basetypes.KindFunction, Name: "Authenticate",
		QualName: "other.Authenticate", FilePath: "auth.py", Language: "python", RepoPrefix: "repo-b",
	})
	hits, err := store.SearchSymbolsContext(t.Context(), graph_store.SymbolQuery{
		Query: "auth", Limit: 10, RepoPrefix: "repo-a", Language: "go",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].NodeID != "repo-a:auth" {
		t.Fatalf("hits = %+v, want filtered auth node", hits)
	}
}
func TestSearchSymbolsContextUpdatesAndDeletesDocuments(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "node", Kind: basetypes.KindFunction, Name: "Before", FilePath: "main.go"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "node", Kind: basetypes.KindFunction, Name: "After", FilePath: "main.go"})
	hits, err := store.SearchSymbolsContext(t.Context(), graph_store.SymbolQuery{Query: "after", Limit: 10})
	if err != nil || len(hits) != 1 {
		t.Fatalf("after hits = %+v, err=%v", hits, err)
	}
	store.EvictFileContext(context.Background(), "main.go")
	hits, err = store.SearchSymbolsContext(t.Context(), graph_store.SymbolQuery{Query: "after", Limit: 10})
	if err != nil || len(hits) != 0 {
		t.Fatalf("deleted hits = %+v, err=%v, want empty", hits, err)
	}
}
func TestSearchIndexCapabilityReflectsDatabaseState(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if available, err := store.SearchIndexAvailableContext(context.Background()); err != nil || !available {
		t.Fatal("search index should be available after store creation")
	}
	if _, err := store.db.Exec(`DROP TABLE node_search_fts`); err != nil {
		t.Fatal(err)
	}
	if available, err := store.SearchIndexAvailableContext(context.Background()); err != nil || available {
		t.Fatal("search index should be unavailable after the FTS table is removed")
	}
}

// TestRepairSearchIndexRemovesDuplicateDocuments verifies stale FTS rows are repaired.
func TestRepairSearchIndexRemovesDuplicateDocuments(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "node", Kind: basetypes.KindFunction, Name: "Authenticate", FilePath: "main.go",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO node_search_fts SELECT node_id, repo_prefix, kind, language, name, qual_name, file_path, doc FROM node_search_fts WHERE node_id = 'node'`); err != nil {
		t.Fatal(err)
	}
	if err := repairSearchIndexIfNeeded(store.db); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM node_search_fts WHERE node_id = 'node'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("FTS rows for node = %d, want 1", count)
	}
}
