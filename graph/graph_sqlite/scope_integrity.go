package graph_sqlite

import (
	"context"
	"fmt"
)

// ValidateScopeIntegrityContext verifies that every persisted scope reference
// has a canonical row in code_scopes before an index is reused.
func (s *Store) ValidateScopeIntegrityContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `
		SELECT DISTINCT n.scope_id
		FROM nodes n
		LEFT JOIN code_scopes c ON c.scope_id = n.scope_id
		WHERE n.scope_id <> '' AND c.scope_id IS NULL
		UNION
		SELECT DISTINCT b.scope_id
		FROM import_bindings b
		LEFT JOIN code_scopes c ON c.scope_id = b.scope_id
		WHERE b.scope_id <> '' AND c.scope_id IS NULL
		ORDER BY 1`)
	if err != nil {
		return backendErr("scope_integrity_query", err)
	}
	defer rows.Close()
	if rows.Next() {
		var scopeID string
		if err := rows.Scan(&scopeID); err != nil {
			return backendErr("scope_integrity_scan", err)
		}
		return fmt.Errorf("scope %q is not registered", scopeID)
	}
	if err := rows.Err(); err != nil {
		return backendErr("scope_integrity_rows", err)
	}
	return nil
}
