package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/scope"
)

// ValidateScopeIntegrityContext verifies persisted scope identities and the
// candidate sidecars derived from JSON. It does not semantically audit every
// persisted node and edge.
func (s *Store) ValidateScopeIntegrityContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if err := s.validateRegisteredScopes(ctx); err != nil {
		return err
	}
	var scoped bool
	if err := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM code_scopes) OR
		EXISTS(SELECT 1 FROM nodes WHERE scope_id<>'') OR
		EXISTS(SELECT 1 FROM import_bindings WHERE scope_id<>'') OR
		EXISTS(SELECT 1 FROM import_binding_unit_candidates WHERE scope_id<>'') OR
		EXISTS(SELECT 1 FROM file_mtimes WHERE scope_id<>'') OR
		EXISTS(SELECT 1 FROM repo_index_state WHERE scope_id<>'') OR
		EXISTS(SELECT 1 FROM constant_values WHERE scope_id<>'') OR
		EXISTS(SELECT 1 FROM ref_facts WHERE scope_id<>'')`).Scan(&scoped); err != nil {
		return backendErr("scope_registry_presence", err)
	}
	if scoped {
		if err := s.validatePersistedScopeReferences(ctx); err != nil {
			return err
		}
	}
	if err := s.validateImportBindingIdentityIntegrity(ctx); err != nil {
		return err
	}
	if err := s.validateImportBindingCandidateIntegrity(ctx); err != nil {
		return err
	}
	return s.validateEdgeCandidateIntegrity(ctx)
}

// validateRegisteredScopes verifies every registry row has a canonical scope identity.
func (s *Store) validateRegisteredScopes(ctx context.Context) error {
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `SELECT workspace_id, repo_prefix, project_id, scope_id FROM code_scopes ORDER BY scope_id`)
	if err != nil {
		return backendErr("scope_registry_integrity_query", err)
	}
	defer rows.Close()
	for rows.Next() {
		var value scope.CodeScope
		if err := rows.Scan(&value.WorkspaceID, &value.RepoPrefix, &value.ProjectID, &value.ScopeID); err != nil {
			return backendErr("scope_registry_integrity_scan", err)
		}
		if err := scope.ValidateCodeScope(value); err != nil {
			return fmt.Errorf("scope registry contains invalid scope %q: %v; rebuild required", value.ScopeID, err)
		}
	}
	if err := rows.Err(); err != nil {
		return backendErr("scope_registry_integrity_rows", err)
	}
	return nil
}

// validatePersistedScopeReferences verifies scoped table tuples against the registry.
func (s *Store) validatePersistedScopeReferences(ctx context.Context) error {
	row := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT table_name, scope_id FROM (
		SELECT 'nodes' AS table_name, n.scope_id FROM nodes n LEFT JOIN code_scopes c ON c.scope_id=n.scope_id
		WHERE c.scope_id IS NULL OR n.workspace_id<>c.workspace_id OR n.repo_prefix<>c.repo_prefix OR n.project_id<>c.project_id
		UNION ALL
		SELECT 'import_bindings', b.scope_id FROM import_bindings b LEFT JOIN code_scopes c ON c.scope_id=b.scope_id
		WHERE c.scope_id IS NULL OR b.workspace_id<>c.workspace_id OR b.repo_prefix<>c.repo_prefix OR b.project_id<>c.project_id
		UNION ALL
		SELECT 'import_binding_unit_candidates', b.scope_id FROM import_binding_unit_candidates b LEFT JOIN code_scopes c ON c.scope_id=b.scope_id
		WHERE c.scope_id IS NULL OR b.project_id<>c.project_id
		UNION ALL
		SELECT 'file_mtimes', f.scope_id FROM file_mtimes f LEFT JOIN code_scopes c ON c.scope_id=f.scope_id
		WHERE c.scope_id IS NULL OR f.repo_prefix<>c.repo_prefix
		UNION ALL
		SELECT 'repo_index_state', r.scope_id FROM repo_index_state r LEFT JOIN code_scopes c ON c.scope_id=r.scope_id
		WHERE c.scope_id IS NULL OR r.workspace_id<>c.workspace_id OR r.repo_prefix<>c.repo_prefix OR r.project_id<>c.project_id
		UNION ALL
		SELECT 'constant_values', v.scope_id FROM constant_values v LEFT JOIN code_scopes c ON c.scope_id=v.scope_id
		WHERE c.scope_id IS NULL OR v.workspace_id<>c.workspace_id OR v.repo_prefix<>c.repo_prefix
		UNION ALL
		SELECT 'ref_facts', f.scope_id FROM ref_facts f LEFT JOIN code_scopes c ON c.scope_id=f.scope_id
		WHERE c.scope_id IS NULL OR f.workspace_id<>c.workspace_id OR f.repo_prefix<>c.repo_prefix
	) ORDER BY table_name, scope_id LIMIT 1`)
	var tableName, scopeID string
	if err := row.Scan(&tableName, &scopeID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return backendErr("scope_reference_integrity", err)
	}
	return fmt.Errorf("table %s contains invalid scope reference %q; rebuild required", tableName, scopeID)
}

// validateImportBindingIdentityIntegrity rejects incomplete authoritative binding identities.
func (s *Store) validateImportBindingIdentityIntegrity(ctx context.Context) error {
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `SELECT import_site_id, resolution_source FROM import_bindings`)
	if err != nil {
		return backendErr("import_binding_identity_integrity_query", err)
	}
	defer rows.Close()
	for rows.Next() {
		var importSiteID, resolutionSource string
		if err := rows.Scan(&importSiteID, &resolutionSource); err != nil {
			return backendErr("import_binding_identity_integrity_scan", err)
		}
		if strings.TrimSpace(importSiteID) == "" || strings.TrimSpace(resolutionSource) == "" {
			return fmt.Errorf("import binding identity is incomplete; rebuild required")
		}
	}
	return backendErr("import_binding_identity_integrity_rows", rows.Err())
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
