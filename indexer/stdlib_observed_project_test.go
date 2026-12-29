package indexer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestStdlibObservedCommonsCLIProjectPathChain separates catalog and project-source boundaries.
func TestStdlibObservedCommonsCLIProjectPathChain(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full frozen Commons CLI repository indexing in short mode")
	}
	root, err := testfixture.Path("others/lexical-real-projects/commons-cli")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				t.Log("querying original project call chain")
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "testCreateURL", Depth: 1})
				require.NoError(t, err)
				var names, boundaries []string
				var projectSource bool
				for _, node := range result.Nodes {
					names = append(names, node.QualName)
					if node.Name == "createURL" {
						projectSource = strings.HasSuffix(node.FilePath, "src/main/java/org/apache/commons/cli/TypeHandler.java") && node.StartLine == 145
					}
				}
				require.True(t, projectSource, "application methods must bind to indexed source, never a catalog surrogate")
				require.ElementsMatch(t, []string{"java.nio.file.Paths.get", "java.nio.file.Path.toAbsolutePath", "java.nio.file.Path.toUri", "java.net.URI.toURL", "java.net.URL.toString", "org.apache.commons.cli.TypeHandler.createURL"}, names)
				for _, boundary := range result.Boundaries {
					boundaries = append(boundaries, boundary.CallName)
				}
				require.Equal(t, []string{"assertEquals"}, boundaries)
				t.Logf("original project: resolved=%v remaining_boundaries=%v", names, boundaries)
			}
			check()
			t.Log("closing project indexer")
			require.NoError(t, idx.Close())
			t.Log("reopening project store")
			store = reopen()
			check()
		})
	}
}
