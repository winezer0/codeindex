package indexer_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
)

// TestStdlibObservedConstructorLifecycle replays original constructor facts through batch publication and reopen.
func TestStdlibObservedConstructorLifecycle(t *testing.T) {
	// Keep this four-file regression in short mode: it guards atomic resolver publication.
	fixture, err := testfixture.Path("others/lexical-real-projects/commons-cli")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			for _, rel := range []string{"src/test/java/org/apache/commons/cli/bug/BugCLI266Test.java", "src/main/java/org/apache/commons/cli/Option.java", "src/main/java/org/apache/commons/cli/OptionGroup.java", "src/main/java/org/apache/commons/cli/Options.java"} {
				data, err := os.ReadFile(filepath.Join(fixture, rel))
				require.NoError(t, err)
				file := filepath.Join(root, rel)
				require.NoError(t, os.MkdirAll(filepath.Dir(file), 0700))
				require.NoError(t, os.WriteFile(file, data, 0600))
			}
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				require.NoError(t, store.VerifyEdgeIdentitiesContext(t.Context()))
				var sites []int
				for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
					if basetypes.ToNodeFromID(edge.From).Name != "buildOptionsGroup" || (edge.Line != 40 && edge.Line != 41) {
						continue
					}
					if edge.Kind == basetypes.EdgeInstantiates {
						target := basetypes.ToNodeFromID(edge.To)
						require.True(t, target.IsResolved)
						require.Equal(t, basetypes.KindType, target.NodeKind)
						require.Equal(t, "OptionGroup", target.Name)
						require.NotEmpty(t, edge.Meta[basetypes.MetaOccurrenceID])
						sites = append(sites, edge.Line)
					}
					if edge.Kind == basetypes.EdgeCalls {
						require.NotEqual(t, "OptionGroup", basetypes.ToNodeFromID(edge.To).Name, "obsolete constructor calls must not be recreated")
					}
				}
				require.ElementsMatch(t, []int{40, 41}, sites)
			}
			check()
			updated, err := idx.ReindexFilesContext(t.Context(), root, []string{"src/test/java/org/apache/commons/cli/bug/BugCLI266Test.java"})
			require.NoError(t, err)
			require.Empty(t, updated.FailedFiles)
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
