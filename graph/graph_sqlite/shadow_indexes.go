package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
)

const (
	privateStagingPathError     = "sqlite private staging: a real file path is required"
	privateStagingCreateError   = "sqlite private staging: exclusive create: %w"
	privateStagingCloseError    = "sqlite private staging: close reservation: %w"
	privateStagingCleanupError  = "sqlite private staging: remove failed reservation: %w"
	privateStagingSidecarError  = "sqlite private staging: sidecar already exists: %s"
	privateStagingInspectError  = "sqlite private staging: inspect sidecar: %w"
	shadowIndexProbeOperation   = "shadow_private_index_probe"
	shadowIndexDropOperation    = "shadow_private_index_drop"
	shadowIndexBuildOperation   = "shadow_private_index_build"
	shadowIndexAbortOperation   = "shadow_private_begin_rollback"
	privateGraphFactsSQL        = `SELECT EXISTS(SELECT 1 FROM nodes) OR EXISTS(SELECT 1 FROM edges)`
	secondaryEdgeIndexesDropSQL = `DROP INDEX edges_by_from;
DROP INDEX edges_by_to;
DROP INDEX edges_by_kind;`
)

// preparePrivateShadowIndexesContext defers only read-side edge indexes in a new private graph.
// Call before repository clearing so previous direct writes cannot appear fresh.
func (s *Store) preparePrivateShadowIndexesContext(ctx context.Context) error {
	if !s.privateNewStaging {
		return nil
	}
	var hasFacts bool
	if err := s.shadowTx.QueryRowContext(ctx, privateGraphFactsSQL).Scan(&hasFacts); err != nil {
		return backendErr(shadowIndexProbeOperation, err)
	}
	if hasFacts {
		s.privateNewStaging = false
		return nil
	}
	var schemaVersion int
	if err := s.shadowTx.QueryRowContext(ctx, privateSchemaVersionSQL).Scan(&schemaVersion); err != nil {
		return err
	}
	if _, err := s.shadowTx.ExecContext(ctx, secondaryEdgeIndexesDropSQL); err != nil {
		return backendErr(shadowIndexDropOperation, err)
	}
	s.shadowEdgeIndexesDeferred = true
	if schemaVersion == s.privateSchemaVersion {
		if err := s.shadowTx.QueryRowContext(ctx, privateSchemaVersionSQL).Scan(&s.shadowEdges.schemaVersion); err != nil {
			return err
		}
		s.shadowEdges.qualified = true
	}
	return nil
}

// restorePrivateShadowIndexesContext rebuilds the canonical indexes before the same transaction commits.
func (s *Store) restorePrivateShadowIndexesContext(ctx context.Context) error {
	if !s.shadowEdgeIndexesDeferred {
		return nil
	}
	_, err := s.shadowTx.ExecContext(ctx, secondaryEdgeIndexesSQL)
	return backendErr(shadowIndexBuildOperation, err)
}

// rollbackPrivateShadowBegin releases a failed private begin before its caller can install cleanup.
// Both shadow entry points invoke it while holding writeMu.
func (s *Store) rollbackPrivateShadowBegin(err *error) {
	if *err == nil || !s.privateNewStaging || s.shadowTx == nil {
		return
	}
	rollbackErr := s.shadowTx.Rollback()
	s.resetShadowState()
	if rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
		*err = errors.Join(*err, backendErr(shadowIndexAbortOperation, rollbackErr))
	}
}

// abortPrivateShadowForClose releases private shadow work before checkpointing.
func (s *Store) abortPrivateShadowForClose() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if !s.privateNewStaging {
		return nil
	}
	var err error
	if s.shadowTx != nil {
		err = s.shadowTx.Rollback()
		if errors.Is(err, sql.ErrTxDone) {
			err = nil
		}
	}
	s.resetShadowState()
	return backendErr(shadowIndexAbortOperation, err)
}
