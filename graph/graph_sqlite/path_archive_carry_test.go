package graph_sqlite

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// TestCarryPathArchiveUsesCurrentResultRows checks that an old staged copy cannot resurrect pruned paths.
func TestCarryPathArchiveUsesCurrentResultRows(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	published, staged := filepath.Join(root, "published.sqlite"), filepath.Join(root, "staged.sqlite")
	store, err := Open(published)
	require.NoError(t, err)
	defer store.Close()
	source, err := store.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.NoError(t, store.Seal(ctx))

	limits := PathArchiveLimits{MaxPaths: 5, MaxPayloadBytes: 512, Retention: time.Minute}
	a, err := NewPathArchive(published, limits)
	require.NoError(t, err)
	now := time.Unix(12345, 0)
	a.now = func() time.Time { return now }
	scope := graph_store.PathArchiveScope{Graph: source, SnapshotID: "historic"}
	entry := graph_store.ArchivedPath{ID: "A", Data: []byte("expires in staging")}
	require.NoError(t, a.Publish(ctx, scope, []graph_store.ArchivedPath{entry}, func(left, right []byte) (bool, error) {
		return bytes.Equal(left, right), nil
	}))
	require.NoError(t, CopyIndexSnapshot(ctx, published, staged))
	now = now.Add(time.Minute)
	removed, err := a.Prune(ctx, source.InstanceID)
	require.NoError(t, err)
	require.EqualValues(t, 1, removed)
	require.NoError(t, WithIndexFileGuard(ctx, published, func() error {
		return CarryPathArchive(ctx, published, staged)
	}))
	dest, err := NewPathArchive(staged, limits)
	require.NoError(t, err)
	// Read at the old time to distinguish physical deletion from ordinary expiry.
	dest.now = func() time.Time { return now.Add(-time.Minute) }
	rows, err := dest.Read(ctx, scope, []string{entry.ID})
	require.NoError(t, err)
	require.ErrorIs(t, rows[0].Err, graph_store.ErrArchivedPathMissing)
}
