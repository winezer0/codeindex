package graph_sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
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
	for _, table := range []string{"scope_identity_meta", "search_index_meta", "repo_index_state", "node_ordinals"} {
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

// TestOpenRejectsPreviousSchemaVersion verifies databases are rebuilt instead of migrated.
func TestOpenRejectsPreviousSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "previous.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE codeindex_meta SET schema_version = ? WHERE id = 1`, databaseSchemaVersion-1); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = Open(path)
	if err == nil || !strings.Contains(err.Error(), "rebuild required") {
		t.Fatalf("Open error = %v, want rebuild required", err)
	}
}

// TestOpenRejectsMissingCallBoundaryColumns verifies call boundary columns are contractual.
func TestOpenRejectsMissingCallBoundaryColumns(t *testing.T) {
	tests := map[string]struct {
		mutate  string
		wantErr string
	}{
		"nodes": {
			mutate:  `ALTER TABLE nodes DROP COLUMN call_boundary_kind`,
			wantErr: "missing column call_boundary_kind",
		},
		"edges": {
			mutate:  `ALTER TABLE edges DROP COLUMN call_boundary_kind`,
			wantErr: "missing column call_boundary_kind",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "missing-call-boundary.sqlite")
			store, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(test.mutate); err != nil {
				db.Close()
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			_, err = Open(path)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("Open error = %v, want %q", err, test.wantErr)
			}
		})
	}
}

// TestOpenRejectsIncompleteImportBindingSchema verifies authoritative columns are contractual.
func TestOpenRejectsIncompleteImportBindingSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "incomplete.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE import_bindings DROP COLUMN import_site_id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = Open(path)
	if err == nil || !strings.Contains(err.Error(), "missing column import_site_id") {
		t.Fatalf("Open error = %v, want missing import_site_id", err)
	}
}

// TestOpenRejectsMissingImportBindingCandidateTable verifies the indexed sidecar is contractual.
func TestOpenRejectsMissingImportBindingCandidateTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-candidates.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE import_binding_unit_candidates`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = Open(path)
	if err == nil || !strings.Contains(err.Error(), "required table import_binding_unit_candidates not found; rebuild required") {
		t.Fatalf("Open error = %v, want missing candidate table rebuild error", err)
	}
}

func TestOpenRejectsMalformedImportBindingCandidateSchema(t *testing.T) {
	tests := map[string]struct {
		mutate  string
		wantErr string
	}{
		"missing column": {
			mutate: `DROP TRIGGER import_binding_candidates_after_insert;
				DROP TRIGGER import_binding_candidates_after_update;
				DROP TRIGGER import_binding_candidates_after_delete;
				ALTER TABLE import_binding_unit_candidates DROP COLUMN candidate_ordinal;`,
			wantErr: "missing column candidate_ordinal; rebuild required",
		},
		"wrong primary key": {
			mutate: `DROP TRIGGER import_binding_candidates_after_insert;
				DROP TRIGGER import_binding_candidates_after_update;
				DROP TRIGGER import_binding_candidates_after_delete;
				ALTER TABLE import_binding_unit_candidates RENAME TO old_import_binding_unit_candidates;
				CREATE TABLE import_binding_unit_candidates (
					scope_id TEXT NOT NULL, project_id TEXT NOT NULL, file_path TEXT NOT NULL,
					start_line INTEGER NOT NULL, start_col INTEGER NOT NULL, binding_ordinal INTEGER NOT NULL,
					unit_id TEXT NOT NULL, candidate_ordinal INTEGER NOT NULL,
					PRIMARY KEY (scope_id, project_id, file_path)
				) WITHOUT ROWID;
				DROP TABLE old_import_binding_unit_candidates;`,
			wantErr: "incompatible primary key; rebuild required",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "malformed-candidates.sqlite")
			store, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(test.mutate); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			_, err = Open(path)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("Open error = %v, want %q", err, test.wantErr)
			}
		})
	}
}

// TestImportBindingIdentityColumnsHaveNoEmptyDefaults verifies mandatory identity is explicit.
func TestImportBindingIdentityColumnsHaveNoEmptyDefaults(t *testing.T) {
	for _, fragment := range []string{
		"import_site_id         TEXT NOT NULL DEFAULT ''",
		"resolution_source      TEXT NOT NULL DEFAULT ''",
	} {
		if strings.Contains(schemaSQL, fragment) {
			t.Fatalf("schema contains forbidden empty default %q", fragment)
		}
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

// TestScopeFreshnessRejectsPartialState verifies state fields are absent or present together.
func TestScopeFreshnessRejectsPartialState(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RegisterScopeContext(context.Background(), codeScope); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE code_scopes SET indexed_at=1 WHERE scope_id=?`, codeScope.ScopeID); err == nil {
		t.Fatal("partial freshness state was accepted")
	}
}
