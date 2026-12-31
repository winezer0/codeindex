package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

const databaseSchemaVersion = 24

// SealForkedCopy gives a caller-owned private copy a new index instance and closes it for publication.
// The caller must discard the private copy on failure.
func SealForkedCopy(ctx context.Context, path string) (err error) {
	if err := contextErr(ctx); err != nil {
		return err
	}
	store, err := OpenWithOptions(path, OpenOptions{Purpose: StoreArtifact})
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, store.Close())
		}
	}()
	err = store.writeGraph(ctx, func(tx *sql.Tx) (bool, error) {
		result, err := tx.ExecContext(ctx, `UPDATE codeindex_meta SET index_instance_id=? WHERE id=1`, graph_store.NewSnapshotNamespace())
		if err != nil {
			return false, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		if count != 1 {
			return false, fmt.Errorf("sqlite fork index identity: updated %d metadata rows, want 1", count)
		}
		// Result locators belong to the original index, even when its graph is copied.
		_, err = tx.ExecContext(ctx, "DELETE FROM graph_paths")
		return false, err
	})
	if err != nil {
		return backendErr("fork_index_instance", err)
	}
	return store.Seal(ctx)
}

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
	var instance, generation string
	var retained int
	if err := db.QueryRow(`SELECT index_instance_id, graph_generation, retain_node_ordinals FROM codeindex_meta WHERE id=1`).Scan(&instance, &generation, &retained); err != nil {
		return fmt.Errorf("sqlite node ordinal metadata; rebuild required: %w", err)
	}
	if instance == "" || len(generation) != 32 || retained != 0 {
		return fmt.Errorf("sqlite node ordinal metadata invalid; rebuild required")
	}
	return nil
}
