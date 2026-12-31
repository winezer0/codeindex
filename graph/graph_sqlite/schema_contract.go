// Package graph_sqlite implements a persistent version of the graph.Store interface backed by SQLite.
// It uses the pure-Go modernc.org/sqlite driver with zero CGO dependency, and shares
// the same conformance test suite as the in-memory store (see internal/graph/storetest).
//
// Hot-path queries are precompiled into prepared statements at Open and released together at Close.
// All write operations are serialized through a single Go-level mutex: SQLite internally serializes writes,
// and the extra lock avoids massive SQLITE_BUSY contention during concurrent multi-writer consistency tests;
// read operations under WAL mode can still execute concurrently without being blocked by the write lock.
//
// Node Meta dictionaries are uniformly serialized to JSON for storage (see meta_json.go);
// empty/nil metadata is stored as NULL, so the empty-metadata case incurs no extra row storage overhead.
//
// EdgeIdentityRevisions is maintained by an in-memory atomic counter: it aligns with the in-memory store's
// monotonic change marker and is used to detect changes in graph provenance information;
// the counter does not need to survive process restarts (the in-memory version resets on each New),
// so it is defined as valid only for the lifetime of the process.
package graph_sqlite

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// Store is the SQLite-backed persistent graph store implementation, fully implementing graph_store.Store.

func requireCodeindexSchema(db *sql.DB) error {
	for _, table := range []string{
		"nodes", "node_ordinals", "edges", "code_scopes", "file_mtimes",
		"constant_values", "import_bindings", "import_binding_unit_candidates", "edge_candidate_targets",
		"node_search_fts", "codeindex_meta", "graph_paths", "graph_path_holds", "graph_path_usage",
	} {
		var name string
		err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=? LIMIT 1", table).Scan(&name)
		if err != nil || name != table {
			return fmt.Errorf("sqlite schema: required table %s not found; rebuild required", table)
		}
	}
	for table, contract := range map[string][]string{
		"nodes":                          {"id", "scope_id", "workspace_id", "repo_prefix", "project_id", "file_path", "call_boundary_kind", "access_scopes_json", "access_scope_state", "version", "system_layer"},
		"edges":                          {"from_id", "to_id", "kind", "call_boundary_kind", "file_path", "unresolved_target"},
		"code_scopes":                    {"scope_id", "workspace_id", "repo_prefix", "project_id", "indexed_sha", "dirty", "indexed_at", "workspace_fp", "node_count", "edge_count", "analysis_contract_snapshot"},
		"codeindex_meta":                 {"id", "schema_version", "identity_version", "search_index_version", "index_instance_id", "graph_generation", "node_ordinal_high", "retain_node_ordinals"},
		"node_ordinals":                  {"ordinal", "node_id"},
		"graph_paths":                    {"snapshot_id", "source_instance_id", "graph_generation", "path_id", "path_data", "created_at", "expires_at"},
		"graph_path_holds":               {"snapshot_id", "path_id", "owner_id"},
		"graph_path_usage":               {"id", "entries", "payload_bytes"},
		"edge_candidate_targets":         {"edge_id", "target_id", "candidate_ordinal"},
		"file_mtimes":                    {"scope_id", "repo_prefix", "file_path", "mtime_ns"},
		"constant_values":                {"scope_id", "node_id", "file_path", "value"},
		"import_bindings":                {"workspace_id", "scope_id", "repo_prefix", "project_id", "file_path", "language", "import_site_id", "raw_import_path", "import_path", "local_name", "imported_name", "exported_name", "declared_package_name", "unit_hint_kind", "unit_hint_module_id", "unit_hint_logical_path", "unit_hint_display_name", "target_unit_id", "candidate_unit_ids", "start_line", "start_col", "binding_ordinal", "binding_kind", "resolution_source", "origin", "module_class", "resolution_state"},
		"import_binding_unit_candidates": {"scope_id", "project_id", "file_path", "start_line", "start_col", "binding_ordinal", "unit_id", "candidate_ordinal"},
	} {
		if err := requireTableColumns(db, table, contract); err != nil {
			return err
		}
	}
	for table, primaryKey := range map[string][]string{
		"codeindex_meta":                 {"id"},
		"nodes":                          {"id"},
		"node_ordinals":                  {"ordinal"},
		"graph_paths":                    {"snapshot_id", "path_id"},
		"graph_path_holds":               {"snapshot_id", "path_id", "owner_id"},
		"graph_path_usage":               {"id"},
		"code_scopes":                    {"scope_id"},
		"file_mtimes":                    {"scope_id", "file_path"},
		"constant_values":                {"scope_id", "node_id"},
		"import_bindings":                {"scope_id", "project_id", "file_path", "start_line", "start_col", "binding_ordinal"},
		"import_binding_unit_candidates": {"scope_id", "project_id", "file_path", "start_line", "start_col", "binding_ordinal", "unit_id"},
		"edge_candidate_targets":         {"edge_id", "target_id"},
	} {
		if err := requireTablePrimaryKey(db, table, primaryKey); err != nil {
			return err
		}
	}
	return ensureDatabaseMetadata(db, false)
}
func requireTableColumns(db *sql.DB, table string, required []string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return fmt.Errorf("sqlite schema: inspect %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	columns := make(map[string]struct{}, len(required))
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return fmt.Errorf("sqlite schema: inspect %s: %w", table, err)
		}
		columns[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite schema: inspect %s: %w", table, err)
	}
	for _, column := range required {
		if _, ok := columns[column]; !ok {
			return fmt.Errorf("sqlite schema: table %s is missing column %s; rebuild required", table, column)
		}
	}
	return nil
}
func requireTablePrimaryKey(db *sql.DB, table string, required []string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return fmt.Errorf("sqlite schema: inspect primary key %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	primaryKey := make(map[int]string, len(required))
	for rows.Next() {
		var cid, notNull, keyOrdinal int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &keyOrdinal); err != nil {
			return fmt.Errorf("sqlite schema: inspect primary key %s: %w", table, err)
		}
		if keyOrdinal > 0 {
			primaryKey[keyOrdinal] = name
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite schema: inspect primary key %s: %w", table, err)
	}
	if len(primaryKey) != len(required) {
		return fmt.Errorf("sqlite schema: table %s has an incompatible primary key; rebuild required", table)
	}
	for ordinal, column := range required {
		if primaryKey[ordinal+1] != column {
			return fmt.Errorf("sqlite schema: table %s has an incompatible primary key; rebuild required", table)
		}
	}
	return nil
}

// walCheckpointInterval is the period for runCheckpointLoop to periodically flush and
// truncate the WAL log — 5 minutes. Under steady write load it bounds the log volume
