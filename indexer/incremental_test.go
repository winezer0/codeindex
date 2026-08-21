package indexer_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
)

func TestInvalidateFilesContextRemovesGraphAndImportState(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/incremental\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package sample\nimport \"example.com/incremental\"\nfunc Main() { Run() }\n"), 0644))

	idx, graph := NewIndexerForTest(t, indexer.DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	require.NotEmpty(t, graph_testutil.FileNodes(t, context.Background(), graph, "main.go"))
	require.NotEmpty(t, graph_testutil.FileNodes(t, context.Background(), graph, "lib.go"))

	result, err := idx.InvalidateFilesContext(t.Context(), dir, []string{
		filepath.Join(dir, "lib.go"),
		"main.go",
		"main.go",
	})
	require.NoError(t, err)
	require.Equal(t, []string{"lib.go", "main.go"}, result.Files)
	require.NotZero(t, result.NodesRemoved)
	require.NotZero(t, result.EdgesRemoved)
	require.Empty(t, graph_testutil.FileNodes(t, context.Background(), graph, "main.go"))
	require.Empty(t, graph_testutil.FileNodes(t, context.Background(), graph, "lib.go"))
}
