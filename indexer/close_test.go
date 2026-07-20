package indexer_test

import (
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
