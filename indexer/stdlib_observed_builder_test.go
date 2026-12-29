package indexer_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestStdlibObservedCommonsCLIBuilder replays the unchanged original setup before and after reopening.
func TestStdlibObservedCommonsCLIBuilder(t *testing.T) {
	fixture, err := testfixture.Path("others/lexical-real-projects/commons-cli/src/test/java/org/apache/commons/cli/OptionValidatorTest.java")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(root, "OptionValidatorTest.java"), data, 0600))
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				calls, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "setup", Depth: 1})
				require.NoError(t, err)
				targets := map[string]bool{}
				for _, node := range calls.Nodes {
					targets[node.QualName] = true
				}
				require.True(t, targets["java.lang.StringBuilder.indexOf"], "actual original indexOf calls remain unresolved: %v", calls.Boundaries)
				require.True(t, targets["java.lang.StringBuilder.deleteCharAt"], "actual original deleteCharAt calls remain unresolved: %v", calls.Boundaries)
				for _, boundary := range calls.Boundaries {
					require.NotContains(t, []string{"indexOf", "deleteCharAt"}, boundary.CallName)
				}
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
