package graph_sqlite

import (
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/scope"
)

const databaseSchemaVersion = 13

// ensureDatabaseMetadata initializes and validates the singleton database metadata row.
func ensureDatabaseMetadata(db *sql.DB, fresh bool) error {
	if fresh {
		if _, err := db.Exec(`INSERT INTO codeindex_meta(id, schema_version, identity_version, search_index_version) VALUES (1, ?, ?, ?)`, databaseSchemaVersion, scope.IdentityVersion, searchIndexVersion); err != nil {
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
	return nil
}
