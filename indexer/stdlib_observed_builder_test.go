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
				require.True(t, targets["java.lang.Character.toString"], "actual original character conversion remains unresolved: %v", calls.Boundaries)
				require.True(t, targets["java.lang.String.toCharArray"])
				require.Empty(t, calls.Boundaries)
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}

// TestStdlibObservedCommonsCLICharacterArray preserves the unchanged validator's actual content conversion.
func TestStdlibObservedCommonsCLICharacterArray(t *testing.T) {
	fixture, err := testfixture.Path("others/lexical-real-projects/commons-cli/src/main/java/org/apache/commons/cli/OptionValidator.java")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(root, "OptionValidator.java"), data, 0600))
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				calls, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "validate", Depth: 1})
				require.NoError(t, err)
				var names []string
				for _, node := range calls.Nodes {
					names = append(names, node.QualName)
				}
				require.Contains(t, names, "java.lang.String.toCharArray", "actual original conversion remains unresolved: %v", calls.Boundaries)
				var remaining []string
				var lines []int
				for _, boundary := range calls.Boundaries {
					require.NotEqual(t, "toCharArray", boundary.CallName)
					remaining = append(remaining, boundary.CallName)
					lines = append(lines, boundary.Edge.Line)
				}
				require.Equal(t, []string{"format", "format"}, remaining, "unmodeled formatting must remain explicit")
				require.Equal(t, []int{125, 132}, lines)
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
