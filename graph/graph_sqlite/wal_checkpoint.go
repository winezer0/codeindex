package graph_sqlite

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// StorePurpose describes the immutable maintenance lifetime, independently of index deferral.
type StorePurpose uint8

const (
	// StoreOnline retains automatic and low-priority periodic maintenance.
	StoreOnline StorePurpose = iota
	// StoreArtifact retains automatic checkpoints, skips periodic maintenance and requires explicit sealing.
	StoreArtifact
)

// CheckpointMode selects the required completion contract.
type CheckpointMode uint8

const (
	// CheckpointPassive makes progress without waiting for SQLite readers or writers.
	CheckpointPassive CheckpointMode = iota
	// CheckpointTruncate requires the WAL to be completely drained.
	CheckpointTruncate
	walCheckpointInterval       = 5 * time.Minute
	checkpointOperationTimeout  = 5 * time.Second
	checkpointPassiveSQL        = "PRAGMA main.wal_checkpoint(PASSIVE)"
	checkpointTruncateSQL       = "PRAGMA main.wal_checkpoint(TRUNCATE)"
	checkpointBackgroundFailure = "sqlite background checkpoint failed"
	defaultAutoCheckpointPages  = 1000
)

var (
	ErrCheckpointIncomplete        = errors.New("sqlite checkpoint did not complete")
	ErrCheckpointActiveTransaction = errors.New("sqlite checkpoint requires the shadow transaction to finish")
	ErrCheckpointUnsupported       = errors.New("sqlite checkpoint requires a writable WAL database")
	ErrStoreNotSealed              = errors.New("sqlite store closed without a completed seal")
	errCheckpointMode              = errors.New("sqlite checkpoint mode is invalid")
	errStorePurpose                = errors.New("sqlite store purpose is invalid")
)

// CheckpointResult preserves SQLite's status rather than equating SQL execution with completion.
type CheckpointResult struct {
	Mode               CheckpointMode
	Busy               bool
	WALFrames          int
	CheckpointedFrames int
	Skipped            bool
	WaitDuration       time.Duration
	SQLDuration        time.Duration
	executed           bool
}

// Complete reports whether the requested checkpoint contract was fulfilled.
func (result CheckpointResult) Complete() bool {
	if !result.executed || result.Skipped || result.Busy {
		return false
	}
	if result.Mode == CheckpointTruncate {
		return result.WALFrames <= 0
	}
	return result.WALFrames == result.CheckpointedFrames
}

// Checkpoint coordinates one request with backend writes and reads all three SQLite result columns.
func (s *Store) Checkpoint(ctx context.Context, mode CheckpointMode) (result CheckpointResult, err error) {
	result.Mode = mode
	if err := contextErr(ctx); err != nil {
		return result, err
	}
	if mode != CheckpointPassive && mode != CheckpointTruncate {
		return result, errCheckpointMode
	}
	if !s.writableWAL {
		result.Skipped = true
		return result, nil
	}
	started := time.Now()
	if mode == CheckpointPassive {
		if !s.writeMu.TryLock() {
			result.Skipped = true
			return result, nil
		}
	} else if err := s.writeMu.lockContext(ctx); err != nil {
		return result, err
	}
	defer s.writeMu.Unlock()
	result.WaitDuration = time.Since(started)
	if s.shadowTx != nil {
		result.Skipped = true
		if mode == CheckpointTruncate {
			return result, ErrCheckpointActiveTransaction
		}
		return result, nil
	}
	return s.executeCheckpoint(ctx, result)
}

// executeCheckpoint runs only while writeMu is held, including during final close.
func (s *Store) executeCheckpoint(ctx context.Context, result CheckpointResult) (CheckpointResult, error) {
	return executeSQLiteCheckpoint(ctx, s.db, result)
}

// executeSQLiteCheckpoint reads SQLite's completion status for store and publication owners.
func executeSQLiteCheckpoint(ctx context.Context, db readQueryer, result CheckpointResult) (CheckpointResult, error) {
	statement := checkpointPassiveSQL
	if result.Mode == CheckpointTruncate {
		statement = checkpointTruncateSQL
	}
	started := time.Now()
	var busy int
	err := db.QueryRowContext(ctx, statement).Scan(&busy, &result.WALFrames, &result.CheckpointedFrames)
	result.SQLDuration = time.Since(started)
	result.Busy = busy != 0
	result.executed = err == nil
	return result, backendErr("wal_checkpoint", err)
}

// runCheckpointLoop owns one cancellable, low-priority maintenance loop for an online store.
func (s *Store) runCheckpointLoop(ctx context.Context, interval time.Duration) {
	defer close(s.checkpointDone)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.maintainCheckpoint(ctx)
		}
	}
}

// maintainCheckpoint performs the same operation used by explicit maintenance requests.
func (s *Store) maintainCheckpoint(ctx context.Context) {
	bounded, cancel := context.WithTimeout(ctx, checkpointOperationTimeout)
	defer cancel()
	if _, err := s.Checkpoint(bounded, CheckpointPassive); err != nil && ctx.Err() == nil {
		slog.Warn(checkpointBackgroundFailure, "error", err)
	}
}

// stopCheckpointLoop cancels maintenance before shutdown takes the write gate.
func (s *Store) stopCheckpointLoop(ctx context.Context) error {
	if s.checkpointCancel == nil {
		return nil
	}
	s.stopOnce.Do(s.checkpointCancel)
	select {
	case <-s.checkpointDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
