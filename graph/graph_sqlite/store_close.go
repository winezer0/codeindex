package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
)

// Seal drains the WAL and closes the writer before an artifact can be copied or published.
// An unfinished transaction is rolled back and reported as failure, never sealed as a partial graph.
func (s *Store) Seal(ctx context.Context) error { return s.finish(ctx, true) }

// Close releases the backend with bounded best-effort maintenance; it does not claim artifact readiness.
func (s *Store) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), checkpointOperationTimeout)
	defer cancel()
	return s.finish(ctx, false)
}

// finish serializes shutdown and retains its result for repeated callers.
func (s *Store) finish(ctx context.Context, seal bool) error {
	if err := s.closeGate.lockContext(ctx); err != nil {
		return err
	}
	defer s.closeGate.Unlock()
	if s.closed {
		if seal && !s.sealed {
			return errors.Join(s.closeErr, ErrStoreNotSealed)
		}
		return s.closeErr
	}
	if err := s.stopCheckpointLoop(ctx); err != nil {
		return err
	}
	if err := s.writeMu.lockContext(ctx); err != nil {
		return err
	}
	defer s.writeMu.Unlock()
	var operationErr error
	if s.shadowTx != nil {
		if seal {
			operationErr = ErrCheckpointActiveTransaction
		}
		operationErr = errors.Join(operationErr, s.rollbackShadowForClose())
	}
	if seal && !s.writableWAL {
		operationErr = errors.Join(operationErr, ErrCheckpointUnsupported)
	}
	if s.writableWAL && operationErr == nil {
		mode := CheckpointPassive
		if seal {
			mode = CheckpointTruncate
		}
		result, err := s.executeCheckpoint(ctx, CheckpointResult{Mode: mode})
		operationErr = err
		if seal && err == nil && !result.Complete() {
			operationErr = ErrCheckpointIncomplete
		}
	}
	s.closeErr = errors.Join(operationErr, s.closeStatements(), s.db.Close())
	s.closed = true
	s.sealed = seal && s.closeErr == nil
	return s.closeErr
}

// rollbackShadowForClose releases both ordinary and artifact transactions before closing the pool.
func (s *Store) rollbackShadowForClose() error {
	err := s.shadowTx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		err = nil
	}
	s.resetShadowState()
	return backendErr("shadow_close_rollback", err)
}

// closeStatements releases every prepared statement and preserves close failures.
func (s *Store) closeStatements() error {
	statements := []*sql.Stmt{
		s.stmtInsertNode, s.stmtGetNode, s.stmtGetNodePair, s.stmtGetNodeByQual, s.stmtFindByName, s.stmtFileNodes,
		s.stmtAllNodes, s.stmtRepoStatsNodes, s.stmtRepoStatsEdges, s.stmtRepoNodeCount, s.stmtRepoEdgeCount,
		s.stmtAllRepoCountsNodes, s.stmtAllRepoCountsEdges, s.stmtInsertEdge, s.stmtOutEdges, s.stmtInEdges,
		s.stmtAllEdges, s.stmtEdgeCount, s.stmtRemoveEdge, s.stmtUpdateEdgeOrigin, s.stmtUpdateEdgeAttrs,
		s.stmtSelectEdgeOrigin, s.stmtDeleteEdgeByKey, s.stmtSelectFileNodeIDs,
	}
	var err error
	for _, statement := range statements {
		if statement != nil {
			err = errors.Join(err, statement.Close())
		}
	}
	return err
}
