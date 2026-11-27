package graph_sqlite

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenWithOptionsAppliesConnectionAndPageCacheBudgets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.sqlite")
	store, err := OpenWithOptions(path, OpenOptions{MaxOpenConnections: 2, PageCacheBytes: 64 << 10})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	wantConnections := 2
	if runtime.NumCPU() < wantConnections {
		wantConnections = runtime.NumCPU()
	}
	require.Equal(t, wantConnections, store.db.Stats().MaxOpenConnections)
	var pageCacheKiB int
	require.NoError(t, store.db.QueryRow(`PRAGMA cache_size`).Scan(&pageCacheKiB))
	require.Equal(t, -64, pageCacheKiB, "negative cache_size values are kilobyte budgets")
}

func TestOpenRetainsGeneralPurposeCacheDefaults(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	require.Equal(t, 1, store.db.Stats().MaxOpenConnections)
	var pageCacheKiB int
	require.NoError(t, store.db.QueryRow(`PRAGMA cache_size`).Scan(&pageCacheKiB))
	require.Equal(t, -32768, pageCacheKiB)
}
