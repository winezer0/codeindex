package graph_sqlite

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/scope"
)

// TestDatabaseMetadataIsSingleton verifies all database-wide version markers use one row.
func TestDatabaseMetadataIsSingleton(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	var count int
	if err := store.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM codeindex_meta`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("codeindex_meta rows = %d, want 1", count)
	}
	var schemaVersion, identityVersion, searchVersion int
	if err := store.db.QueryRowContext(context.Background(), `SELECT schema_version, identity_version, search_index_version FROM codeindex_meta WHERE id = 1`).Scan(&schemaVersion, &identityVersion, &searchVersion); err != nil {
		t.Fatal(err)
	}
	if schemaVersion != databaseSchemaVersion || identityVersion != scope.IdentityVersion || searchVersion != searchIndexVersion {
		t.Fatalf("metadata versions = %d/%d/%d, want %d/%d/%d", schemaVersion, identityVersion, searchVersion, databaseSchemaVersion, scope.IdentityVersion, searchIndexVersion)
	}
	for _, table := range []string{"scope_identity_meta", "search_index_meta"} {
		var name string
		err := store.db.QueryRowContext(context.Background(), `SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
		if err == nil {
			t.Fatalf("legacy metadata table %q still exists", name)
		}
		if err != sql.ErrNoRows {
			t.Fatalf("check legacy metadata table %q: %v", table, err)
		}
	}
	var legacyColumn int
	if err := store.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM pragma_table_info('code_scopes') WHERE name = 'identity_version'`).Scan(&legacyColumn); err != nil {
		t.Fatal(err)
	}
	if legacyColumn != 0 {
		t.Fatal("code_scopes still persists identity_version")
	}
}

// TestRemovedEnrichmentTablesAbsent verifies deprecated enrichment sidecars are not part of the schema.
func TestRemovedEnrichmentTablesAbsent(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, table := range []string{"churn_enrichment", "coverage_enrichment", "release_enrichment", "blame_enrichment"} {
		var count int
		if err := store.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil {
			t.Fatalf("check removed table %q: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("removed table %q still exists", table)
		}
	}
}

// TestEdgeSchemaStoresOriginWithoutDerivedConfidence verifies edge persistence keeps facts only.
func TestEdgeSchemaStoresOriginWithoutDerivedConfidence(t *testing.T) {
	start := strings.Index(schemaSQL, "CREATE TABLE IF NOT EXISTS edges (")
	if start < 0 {
		t.Fatal("edges table definition is missing")
	}
	remainder := schemaSQL[start:]
	end := strings.Index(remainder, "\n);\n\nCREATE INDEX IF NOT EXISTS edges_by_from")
	if end < 0 {
		t.Fatal("edges table definition is unterminated")
	}
	table := strings.ToLower(remainder[:end])
	if strings.Contains(table, "confidence") {
		t.Fatalf("edges table contains derived confidence column: %s", table)
	}
	if !strings.Contains(table, "origin") {
		t.Fatalf("edges table does not contain origin fact: %s", table)
	}
}
