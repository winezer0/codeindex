package indexprep

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
)

// TestCopyExistingIndexIncludesArchiveWAL verifies a live committed archive reaches a detached copy.
func TestCopyExistingIndexIncludesArchiveWAL(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	source := filepath.Join(dir, "original.sqlite")
	dest := filepath.Join(dir, "detached.sqlite")
	sealedForkFixture(t, source)
	reader, err := graph_sqlite.OpenReadOnlyValidated(source)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })
	base, err := reader.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	limits := graph_sqlite.PathArchiveLimits{MaxPaths: 8, MaxPayloadBytes: 1024, Retention: time.Hour}
	archive, err := graph_sqlite.NewPathArchive(source, limits)
	require.NoError(t, err)
	locator := graph_sqlite.PathArchiveScope{Graph: base, SnapshotID: "active"}
	path := graph_sqlite.ArchivedPath{ID: "A", Data: []byte("committed only in WAL")}
	require.NoError(t, reader.WithContextReadSession(ctx, func(_ graph_store.ContextReader) error {
		require.NoError(t, archive.Publish(ctx, locator, []graph_sqlite.ArchivedPath{path}, func(left, right []byte) (bool, error) {
			return bytes.Equal(left, right), nil
		}))
		wal, err := os.Stat(source + "-wal")
		require.NoError(t, err)
		require.Positive(t, wal.Size())
		require.NoError(t, CopyExistingIndex(ctx, source, dest))
		require.NoError(t, ValidateArtifactReady(ctx, dest))
		copied, err := graph_sqlite.NewPathArchive(dest, limits)
		require.NoError(t, err)
		got, err := copied.Read(ctx, locator, []string{"A"})
		require.NoError(t, err)
		require.Equal(t, []graph_sqlite.ArchivedPathLookup{{ArchivedPath: path}}, got)
		return nil
	}))
}
