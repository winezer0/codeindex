package indexer_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

func TestSharedBuiltinGapStableAcrossParseOrder(t *testing.T) {
	const unknown = "package sample\nfunc read(url string, b byte) byte { response := unknownFixtureCall(url); consume(response.Body); return b }"
	const clean = "package sample\nfunc clean(b byte) byte { return b }"
	var expected []string
	for _, workers := range []int{1, 2} {
		for _, gapFirst := range []bool{true, false} {
			t.Run(fmt.Sprintf("workers-%d/gap-first-%t", workers, gapFirst), func(t *testing.T) {
				root := t.TempDir()
				gapFile, cleanFile := "a.go", "z.go"
				if !gapFirst {
					gapFile, cleanFile = cleanFile, gapFile
				}
				require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/sample\n\ngo 1.26.0\n"), 0600))
				require.NoError(t, os.WriteFile(filepath.Join(root, gapFile), []byte(unknown), 0600))
				require.NoError(t, os.WriteFile(filepath.Join(root, cleanFile), []byte(clean), 0600))
				path := filepath.Join(t.TempDir(), "index.sqlite")
				store, err := graph_sqlite.Open(path)
				require.NoError(t, err)
				t.Cleanup(func() { _ = store.Close() })
				options := pipeline.FullValueFlowOptions()
				cfg := DefaultConfig()
				cfg.ParserOptions = options
				cfg.MaxWorkers = workers
				registry := tsmgr.NewRegistry()
				registry.RegisterAllWithOptions(options)
				idx, err := indexer.New(store, registry, cfg, nil)
				require.NoError(t, err)
				t.Cleanup(func() { _ = idx.Close() })
				indexed, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
				require.Positive(t, indexed.Quality.DiagnosticCounts[basetypes.GapValueDefinitionMissing])
				check := func(nodes []*basetypes.Node) []string {
					var catalog *basetypes.Node
					var retained bool
					for _, n := range nodes {
						if n.Name == "byte" && n.Kind == basetypes.KindType && n.SystemLayer == basetypes.SystemLayerBuiltin {
							require.Nil(t, catalog, "the two files must share one builtin identity")
							catalog = n
						}

						if filepath.Base(n.FilePath) == gapFile && n.Meta[basetypes.MetaValueAccess] == basetypes.ValueAccessRead {
							for _, code := range basetypes.ValueFlowGapCodes(n) {
								retained = retained || code == basetypes.GapValueDefinitionMissing
							}
						}
						if filepath.Base(n.FilePath) == cleanFile {
							require.NotContains(t, basetypes.ValueFlowGapCodes(n), basetypes.GapValueDefinitionMissing)
						}
					}
					require.NotNil(t, catalog)
					require.True(t, retained, "the actual source use must retain its gap")
					codes := basetypes.ValueFlowGapCodes(catalog)
					require.NotContains(t, codes, basetypes.GapValueDefinitionMissing)
					return codes
				}
				codes := check(graph_testutil.AllNodes(t, t.Context(), store))
				if workers == 1 && gapFirst {
					expected = codes
				} else {
					require.Equal(t, expected, codes)
				}
				require.NoError(t, idx.Close())
				require.NoError(t, store.Close())
				reopened, err := graph_sqlite.OpenReadOnlyValidated(path)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, reopened.Close()) })
				require.Equal(t, codes, check(graph_testutil.AllNodes(t, t.Context(), reopened)))
			})
		}
	}
}
