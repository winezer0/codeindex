package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer"
)

func TestIndexerCloseIsIdempotentAndRejectsNewIndexing(t *testing.T) {
	idx, _ := NewIndexerForTest(t, indexer.IndexConfig{
		DisableSemanticEnrichment: true,
		CrashIsolation:            false,
	})
	require.NoError(t, idx.Close())
	require.NoError(t, idx.Close())

	_, err := idx.IndexCtx(t.Context(), t.TempDir())

	require.Error(t, err)
	require.Contains(t, err.Error(), "indexer is closed")
}

func TestIndexerIndexCtxRejectsCanceledContextBeforeScanning(t *testing.T) {
	idx, _ := NewIndexerForTest(t, indexer.IndexConfig{
		DisableSemanticEnrichment: true,
		CrashIsolation:            false,
	})
	defer func() { require.NoError(t, idx.Close()) }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := idx.IndexCtx(ctx, t.TempDir())
	require.ErrorIs(t, err, context.Canceled)
}
