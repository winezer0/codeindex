package graph_sqlite

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// pinnedWALReader leaves an older read snapshot behind a committed WAL write.
func pinnedWALReader(t *testing.T, store *Store) *sql.Tx {
	t.Helper()
	ctx := t.Context()
	_, err := store.db.ExecContext(ctx, "CREATE TABLE checkpoint_probe (value INTEGER)")
	require.NoError(t, err)
	reader, err := store.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := reader.Rollback(); !errors.Is(err, sql.ErrTxDone) {
			require.NoError(t, err)
		}
	})
	var count int
	require.NoError(t, reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM checkpoint_probe").Scan(&count))
	writer, err := store.db.Conn(ctx)
	require.NoError(t, err)
	_, err = writer.ExecContext(ctx, "PRAGMA busy_timeout=10")
	require.NoError(t, err)
	_, err = writer.ExecContext(ctx, "INSERT INTO checkpoint_probe VALUES (1)")
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return reader
}

// TestCheckpointCannotReportPinnedWALAsComplete reproduces the discarded SQLite busy result.
func TestCheckpointCannotReportPinnedWALAsComplete(t *testing.T) {
	store, err := OpenWithOptions(filepath.Join(t.TempDir(), "busy.sqlite"), OpenOptions{MaxOpenConnections: 2})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	pinnedWALReader(t, store)
	result, err := store.Checkpoint(t.Context(), CheckpointPassive)
	require.NoError(t, err)
	require.False(t, result.Complete())
	require.Greater(t, result.WALFrames, result.CheckpointedFrames)
	result, err = store.Checkpoint(t.Context(), CheckpointTruncate)
	require.NoError(t, err, "SQLite reports busy in the result row, not as a SQL execution error")
	require.True(t, result.Busy)
	require.False(t, result.Complete())
	require.ErrorIs(t, store.Seal(t.Context()), ErrCheckpointIncomplete)
}
