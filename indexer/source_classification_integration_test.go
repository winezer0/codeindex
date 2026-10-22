package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
)

// TestSourceCallableClassesSurviveIncremental verifies the shared parse boundary
// and later enrichment/publication using the same real source for both backends.
// It remains enabled in short mode as a core ownership/publication regression.
func TestSourceCallableClassesSurviveIncremental(t *testing.T) {
	root, err := filepath.Abs("../../vulndemo/others/go-sec-code")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.ContextGraphWriter = graph_memory.New()
			if backend == "sqlite" {
				sqlite, openErr := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
				require.NoError(t, openErr)
				t.Cleanup(func() { require.NoError(t, sqlite.Close()) })
				store = sqlite
			}
			config := indexer.DefaultConfig()
			config.CrashIsolation = false
			config.EnableLSP = false
			config.EnableSemanticPhase = false
			config.MaxWorkers = 1
			idx, newErr := indexer.New(store, indexer.NewRegistry(), config, nil)
			require.NoError(t, newErr)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			result, indexErr := idx.IndexCtx(t.Context(), root)
			require.NoError(t, indexErr)
			require.Empty(t, result.FailedFiles)
			before := sourceCallableClasses(t, store)
			require.NotEmpty(t, before)
			_, indexErr = idx.ReindexFilesContext(t.Context(), root, []string{"pkg/handler/unsafe/untar.go"})
			require.NoError(t, indexErr)
			require.Equal(t, before, sourceCallableClasses(t, store))
		})
	}
}

// sourceCallableClasses captures complete callable identity and ownership.
func sourceCallableClasses(t *testing.T, store graph_store.ContextGraphWriter) map[string]basetypes.ModuleClass {
	t.Helper()
	reader, ok := store.(graph_store.ContextSnapshotReader)
	require.True(t, ok)
	nodes, err := reader.AllNodesContext(t.Context())
	require.NoError(t, err)
	classes := make(map[string]basetypes.ModuleClass)
	for _, node := range nodes {
		if node.Kind != basetypes.KindFunction && node.Kind != basetypes.KindMethod {
			continue
		}
		if basetypes.HasSourceLocation(node) && !basetypes.IsExternalNode(node) && node.DeclarationOrigin == basetypes.DeclarationSource {
			classes[node.ID] = node.ModuleClass
			require.Equal(t, basetypes.ModuleLocalProject, node.ModuleClass, "%s", node.ID)
		}
	}
	return classes
}
