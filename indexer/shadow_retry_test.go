package indexer

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/internal/testfixture"
)

type retryPublicationStore struct {
	*graph_sqlite.Store
	fail    bool
	commits int
}

// FinishShadowLoadContext injects a commit failure without hiding backend capabilities.
func (store *retryPublicationStore) FinishShadowLoadContext(ctx context.Context) error {
	store.commits++
	if store.fail {
		return errRetryPublication
	}
	return store.Store.FinishShadowLoadContext(ctx)
}

var errRetryPublication = errors.New("injected indexer publication failure")

// TestIndexerShadowFailureRetry verifies the complete lifecycle on the same Indexer instance.
// This fixture-backed publication gate remains enabled in short mode.
func TestIndexerShadowFailureRetry(t *testing.T) {
	disk, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, disk.Close()) })
	store := &retryPublicationStore{Store: disk, fail: true}
	cfg := DefaultConfig()
	cfg.WorkspaceID, cfg.RepoPrefix = "retry-workspace", "retry-repo"
	cfg.EnableLSP, cfg.EnableSemanticPhase, cfg.CrashIsolation = false, false, false
	idx, err := New(store, NewRegistry(), cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	root, err := testfixture.Path("others/builtin-binding/go-lexical")
	require.NoError(t, err)
	for attempt := 1; attempt <= 2; attempt++ {
		_, err = idx.IndexCtx(t.Context(), root)
		require.ErrorIs(t, err, errRetryPublication)
		require.Zero(t, idx.indexCount.Load())
		require.Equal(t, attempt, store.commits)
		require.Same(t, store, idx.graph)
	}
	store.fail = false
	result, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, result.FailedFiles)
	require.EqualValues(t, 1, idx.indexCount.Load())
	require.Equal(t, 3, store.commits)
	require.Same(t, store, idx.graph)
}
