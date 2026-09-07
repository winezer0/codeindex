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
	if err := rows.Close(); err != nil {
		return backendErr("scope_integrity_close", err)
	}
	if err := s.validateImportBindingCandidateIntegrity(ctx); err != nil {
		return err
	}
	return s.validateEdgeCandidateIntegrity(ctx)
}

func (s *Store) validateEdgeCandidateIntegrity(ctx context.Context) error {
	var inconsistent bool
	err := s.readQueryer(ctx).QueryRowContext(ctx, `WITH expected(edge_id, target_id) AS (
		SELECT e.id, j.value FROM edges e, json_each(e.meta, '$.candidate_ids') j WHERE j.value IS NOT NULL
		UNION
		SELECT e.id, json_extract(j.value, '$.candidate_id') FROM edges e, json_each(e.meta, '$.candidate_evidence') j
		WHERE json_extract(j.value, '$.candidate_id') IS NOT NULL
	)
	SELECT EXISTS(
		SELECT edge_id, target_id FROM edge_candidate_targets EXCEPT SELECT edge_id, target_id FROM expected
	) OR EXISTS(
		SELECT edge_id, target_id FROM expected EXCEPT SELECT edge_id, target_id FROM edge_candidate_targets
	)`).Scan(&inconsistent)
	if err != nil {
		return backendErr("edge_candidate_integrity", err)
	}
	if inconsistent {
		return fmt.Errorf("edge candidate index is inconsistent; rebuild required")
	}
	return nil
}

// validateImportBindingCandidateIntegrity verifies the indexed candidate sidecar matches its JSON source.
func (s *Store) validateImportBindingCandidateIntegrity(ctx context.Context) error {
	var unexpected, missing bool
	err := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM import_binding_unit_candidates c
			WHERE NOT EXISTS(SELECT 1 FROM import_bindings b, json_each(b.candidate_unit_ids) j
				WHERE b.scope_id=c.scope_id AND b.project_id=c.project_id AND b.file_path=c.file_path
				AND b.start_line=c.start_line AND b.start_col=c.start_col AND b.binding_ordinal=c.binding_ordinal
				AND j.value=c.unit_id AND CAST(j.key AS INTEGER)=c.candidate_ordinal)),
		EXISTS(SELECT 1 FROM import_bindings b, json_each(b.candidate_unit_ids) j
			WHERE j.value IS NOT NULL AND NOT EXISTS(SELECT 1 FROM import_binding_unit_candidates c
				WHERE b.scope_id=c.scope_id AND b.project_id=c.project_id AND b.file_path=c.file_path
				AND b.start_line=c.start_line AND b.start_col=c.start_col AND b.binding_ordinal=c.binding_ordinal
				AND c.unit_id=j.value AND c.candidate_ordinal=CAST(j.key AS INTEGER)))`).Scan(&unexpected, &missing)
	if err != nil {
		return backendErr("import_binding_candidate_integrity", err)
	}
	if unexpected || missing {
		return fmt.Errorf("import binding candidate index is inconsistent; rebuild required")
	}
	return nil
}
