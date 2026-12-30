package indexer_test

import (
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
)

// TestKotlinImportAliasPersistence preserves exact imported identity across repeated resolution and reindexing.
func TestKotlinImportAliasPersistence(t *testing.T) {
	root, err := testfixture.Path("others/builtin-binding/kotlin-import")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := bindingMatrixStore(t, backend)
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
			require.NoError(t, err)
			var target string
			for _, node := range nodes {
				if node.Kind == basetypes.KindFunction && node.Name == "execute" && node.PkgName == "alpha" {
					target = node.ID
				}
			}
			require.NotEmpty(t, target)
			for round := range 3 {
				if round == 1 {
					_, err = idx.ReindexFilesContext(t.Context(), root, []string{"Caller.kt"})
					require.NoError(t, err)
				}
				_, err = calltarget.New(store).ResolveAllResult(t.Context())
				require.NoError(t, err)
				edge := builtinBindingCall(t, store, "execute", "Service.kt", false)
				require.Equal(t, target, edge.To)
				require.Equal(t, "runService", edge.Meta[basetypes.MetaImportLocalName])
				require.NotContains(t, edge.Meta, basetypes.MetaBuiltinShadowed)
			}
		})
	}
}

// TestKotlinPackageOverloadPersistence resolves source overloads across package directories in both stores.
func TestKotlinPackageOverloadPersistence(t *testing.T) {
	root, err := testfixture.Path("others/builtin-binding/kotlin-lexical-review")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := bindingMatrixStore(t, backend)
			result, err := bindingMatrixIndexer(t, store).IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			for range 2 {
				_, err = calltarget.New(store).ResolveAllResult(t.Context())
				require.NoError(t, err)
				edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
				require.NoError(t, err)
				var selected []int
				for _, edge := range edges {
					target := basetypes.ToNodeFromID(edge.To)
					if edge.Kind != basetypes.EdgeCalls || target.Name != "sourceRun" {
						continue
					}
					require.True(t, target.IsResolved)
					require.Equal(t, basetypes.SystemLayerNone, target.SystemLayer)
					require.Equal(t, "nested/shared.kt", filepath.ToSlash(target.FilePath))
					selected = append(selected, target.StartLine)
				}
				sort.Ints(selected)
				require.Equal(t, []int{3, 4}, selected)
			}
		})
	}
}
