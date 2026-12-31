package graph_sqlite

import (
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

const databaseSchemaVersion = 18

// ensureDatabaseMetadata initializes and validates the singleton database metadata row.
func ensureDatabaseMetadata(db *sql.DB, fresh bool) error {
	if fresh {
		if _, err := db.Exec(`INSERT INTO codeindex_meta(id, schema_version, identity_version, search_index_version, index_instance_id) VALUES (1, ?, ?, ?, ?)`, databaseSchemaVersion, scope.IdentityVersion, searchIndexVersion, graph_store.NewSnapshotNamespace()); err != nil {
			return fmt.Errorf("sqlite database metadata write: %w", err)
		}
	}
	var schemaVersion, identityVersion, searchVersion int
	err := db.QueryRow(`SELECT schema_version, identity_version, search_index_version FROM codeindex_meta WHERE id = 1`).Scan(&schemaVersion, &identityVersion, &searchVersion)
	if err != nil {
		return fmt.Errorf("sqlite database metadata; rebuild required: %w", err)
	}
	if schemaVersion != databaseSchemaVersion {
		return fmt.Errorf("sqlite schema: unsupported database schema version %d, want %d; rebuild required", schemaVersion, databaseSchemaVersion)
	}
	if identityVersion != scope.IdentityVersion {
		return fmt.Errorf("sqlite schema: unsupported scope identity version %d, want %d; rebuild required", identityVersion, scope.IdentityVersion)
	}
	if searchVersion != searchIndexVersion {
		return fmt.Errorf("sqlite schema: unsupported search index version %d, want %d; rebuild required", searchVersion, searchIndexVersion)
	}
	var instance string
	var retained int
	if err := db.QueryRow(`SELECT index_instance_id, retain_node_ordinals FROM codeindex_meta WHERE id=1`).Scan(&instance, &retained); err != nil {
		return fmt.Errorf("sqlite node ordinal metadata; rebuild required: %w", err)
	}
	if instance == "" || retained != 0 {
		return fmt.Errorf("sqlite node ordinal metadata invalid; rebuild required")
	}
	return nil
}
