package graph_sqlite

import (
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/scope"
)

// ensureIdentityVersion records the scope identity contract for a new database
// and rejects any existing database without the current contract marker.
func ensureIdentityVersion(db *sql.DB, fresh bool) error {
	var table string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='scope_identity_meta'`).Scan(&table)
	if err == nil {
		var version int
		if err := db.QueryRow(`SELECT identity_version FROM scope_identity_meta LIMIT 1`).Scan(&version); err != nil {
			return fmt.Errorf("sqlite scope identity metadata; rebuild required: %w", err)
		}
		if version != scope.IdentityVersion {
			return fmt.Errorf("sqlite schema: unsupported scope identity version %d, want %d; rebuild required", version, scope.IdentityVersion)
		}
		return nil
	}
	if err != sql.ErrNoRows {
		return fmt.Errorf("sqlite scope identity metadata lookup: %w", err)
	}
	if !fresh {
		return fmt.Errorf("sqlite schema: scope identity version is unavailable; rebuild required")
	}
	if _, err := db.Exec(`CREATE TABLE scope_identity_meta (identity_version INTEGER NOT NULL)`); err != nil {
		return fmt.Errorf("sqlite scope identity metadata create: %w", err)
	}
	if _, err := db.Exec(`INSERT INTO scope_identity_meta(identity_version) VALUES (?)`, scope.IdentityVersion); err != nil {
		return fmt.Errorf("sqlite scope identity metadata write: %w", err)
	}
	return nil
}
