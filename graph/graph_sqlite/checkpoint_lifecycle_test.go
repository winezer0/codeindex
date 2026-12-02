package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
)

// TestCheckpointPurposeOwnsEveryConnection checks policy before any pooled connection starts work.
func TestCheckpointPurposeOwnsEveryConnection(t *testing.T) {
	for _, purpose := range []StorePurpose{StoreOnline, StoreArtifact} {
		store, err := OpenWithOptions(filepath.Join(t.TempDir(), "policy.sqlite"), OpenOptions{Purpose: purpose, MaxOpenConnections: 2})
		require.NoError(t, err)
		func() {
			defer func() { require.NoError(t, store.Close()) }()
			first, err := store.db.Conn(t.Context())
			require.NoError(t, err)
			defer first.Close()
			second, err := store.db.Conn(t.Context())
			require.NoError(t, err)
			defer second.Close()
			var one, two int
			require.NoError(t, first.QueryRowContext(t.Context(), "PRAGMA wal_autocheckpoint").Scan(&one))
			require.NoError(t, second.QueryRowContext(t.Context(), "PRAGMA wal_autocheckpoint").Scan(&two))
			want := defaultAutoCheckpointPages
			if purpose == StoreArtifact {
				want = 0
			}
			require.Equal(t, want, one)
			require.Equal(t, want, two)
			require.Equal(t, purpose == StoreOnline, store.checkpointCancel != nil)
		}()
	}
}

// TestArtifactPurposeSurvivesPublication separates the lifetime policy from one-use index deferral.
func TestArtifactPurposeSurvivesPublication(t *testing.T) {
	store, err := OpenNewPrivateWithOptions(filepath.Join(t.TempDir(), "artifact.sqlite"), OpenOptions{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.BeginShadowLoadContext(t.Context()))
	result, err := store.Checkpoint(t.Context(), CheckpointPassive)
	require.NoError(t, err)
	require.True(t, result.Skipped)
	require.False(t, result.Complete())
	_, err = store.Checkpoint(t.Context(), CheckpointTruncate)
	require.ErrorIs(t, err, ErrCheckpointActiveTransaction)
	require.NoError(t, store.FinishShadowLoadContext(t.Context()))
	require.False(t, store.privateNewStaging)
	require.Equal(t, StoreArtifact, store.purpose)
	require.Nil(t, store.checkpointCancel)
	require.NoError(t, store.Seal(t.Context()))
	require.NoError(t, store.Seal(t.Context()))
	_, err = store.db.Exec("SELECT 1")
	require.Error(t, err)
}

// TestCheckpointCancellationAndAdmission checks that maintenance never queues behind a backend writer.
func TestCheckpointCancellationAndAdmission(t *testing.T) {
	store, err := OpenWithOptions(filepath.Join(t.TempDir(), "admission.sqlite"), OpenOptions{Purpose: StoreArtifact})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	store.writeMu.Lock()
	result, err := store.Checkpoint(t.Context(), CheckpointPassive)
	require.NoError(t, err)
	require.True(t, result.Skipped)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = store.Checkpoint(ctx, CheckpointTruncate)
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, store.Seal(ctx), context.Canceled)
	store.writeMu.Unlock()
	result, err = store.Checkpoint(t.Context(), CheckpointTruncate)
	require.NoError(t, err)
	require.True(t, result.Complete())
	_, err = store.Checkpoint(nil, CheckpointPassive)
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	_, err = store.Checkpoint(t.Context(), CheckpointMode(99))
	require.ErrorIs(t, err, errCheckpointMode)
}

// TestShutdownRollsBackAllShadowLifetimes checks ordinary stores as well as fresh artifacts.
func TestShutdownRollsBackAllShadowLifetimes(t *testing.T) {
	for _, purpose := range []StorePurpose{StoreOnline, StoreArtifact} {
		path := filepath.Join(t.TempDir(), "rollback.sqlite")
		store, err := OpenWithOptions(path, OpenOptions{Purpose: purpose, MaxOpenConnections: 1})
		require.NoError(t, err)
		require.NoError(t, store.BeginShadowLoadContext(t.Context()))
		_, err = store.shadowTx.ExecContext(t.Context(), "CREATE TABLE must_rollback (value INTEGER)")
		require.NoError(t, err)
		require.NoError(t, store.Close())
		require.NoError(t, store.Close())
		require.ErrorIs(t, store.Seal(t.Context()), ErrStoreNotSealed)
		reader, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		require.NoError(t, err)
		var count int
		require.NoError(t, reader.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name='must_rollback'").Scan(&count))
		require.Zero(t, count)
		require.NoError(t, reader.Close())
	}
}

// TestConcurrentSealAndCloseSharesCompletion checks exactly-once closure under competing owners.
func TestConcurrentSealAndCloseSharesCompletion(t *testing.T) {
	store, err := OpenNewPrivateWithOptions(filepath.Join(t.TempDir(), "concurrent.sqlite"), OpenOptions{})
	require.NoError(t, err)
	var workers sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		workers.Go(func() { results <- store.Seal(t.Context()) })
	}
	workers.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	require.NoError(t, store.Close())
}

// TestFailedCheckpointIsNeverComplete retains errors and rejects sealing uncommitted work.
func TestFailedCheckpointIsNeverComplete(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	result, err := store.Checkpoint(t.Context(), CheckpointPassive)
	require.NoError(t, err)
	require.True(t, result.Skipped)
	require.False(t, result.Complete())
	require.ErrorIs(t, store.Seal(t.Context()), ErrCheckpointUnsupported)
	require.ErrorIs(t, store.Close(), ErrCheckpointUnsupported)
	store, err = OpenWithOptions(filepath.Join(t.TempDir(), "failure.sqlite"), OpenOptions{Purpose: StoreArtifact})
	require.NoError(t, err)
	require.NoError(t, store.BeginShadowLoadContext(t.Context()))
	require.ErrorIs(t, store.Seal(t.Context()), ErrCheckpointActiveTransaction)
	require.ErrorIs(t, store.Close(), ErrCheckpointActiveTransaction)
	result, err = store.Checkpoint(t.Context(), CheckpointTruncate)
	require.Error(t, err)
	require.False(t, result.Complete())
}

// TestMaintenanceSkipsPinnedReaders checks that online maintenance does not perform a blocking truncation.
func TestMaintenanceSkipsPinnedReaders(t *testing.T) {
	store, err := OpenWithOptions(filepath.Join(t.TempDir(), "maintenance.sqlite"), OpenOptions{MaxOpenConnections: 2})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	pinnedWALReader(t, store)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	store.maintainCheckpoint(ctx)
	require.NoError(t, ctx.Err())
	store.writeMu.Lock()
	store.maintainCheckpoint(ctx)
	store.writeMu.Unlock()
	require.NoError(t, ctx.Err())
}

// TestConcurrentCloseAndSealNeverInventsReadiness checks competing lifecycle operations share a single final state.
func TestConcurrentCloseAndSealNeverInventsReadiness(t *testing.T) {
	store, err := OpenNewPrivateWithOptions(filepath.Join(t.TempDir(), "competing.sqlite"), OpenOptions{})
	require.NoError(t, err)
	var workers sync.WaitGroup
	results := make(chan error, 8)
	for i := range 8 {
		workers.Go(func() {
			if i%2 == 0 {
				results <- store.Seal(t.Context())
			} else {
				results <- store.Close()
			}
		})
	}
	workers.Wait()
	close(results)
	for err := range results {
		require.True(t, err == nil || errors.Is(err, ErrStoreNotSealed), "%v", err)
	}
	if store.sealed {
		require.NoError(t, store.Seal(t.Context()))
	} else {
		require.ErrorIs(t, store.Seal(t.Context()), ErrStoreNotSealed)
	}
}

// TestInvalidStorePurposeHasNoFilesystemEffects rejects unsupported maintenance policy before reserving an artifact.
func TestInvalidStorePurposeHasNoFilesystemEffects(t *testing.T) {
	for _, open := range []func(string, OpenOptions) (*Store, error){OpenWithOptions, OpenNewPrivateWithOptions} {
		path := filepath.Join(t.TempDir(), "invalid.sqlite")
		_, err := open(path, OpenOptions{Purpose: StorePurpose(99)})
		require.ErrorIs(t, err, errStorePurpose)
		_, err = os.Stat(path)
		require.ErrorIs(t, err, os.ErrNotExist)
	}
}
