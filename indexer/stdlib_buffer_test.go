package indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestStdlibObservedCommonsCLIBuffer pins actual original calls and preserves third-party boundaries.
func TestStdlibObservedCommonsCLIBuffer(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping original Commons CLI file indexing in short mode; the small native lifecycle remains mandatory")
	}
	fixture, err := testfixture.Path("others/lexical-real-projects/commons-cli/src/test/java/org/apache/commons/cli/HelpFormatterTest.java")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(root, "HelpFormatterTest.java"), data, 0600))
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				calls, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "testPrintOptions", Depth: 1})
				require.NoError(t, err)
				var names, boundaries []string
				for _, node := range calls.Nodes {
					names = append(names, node.QualName)
				}
				for _, boundary := range calls.Boundaries {
					boundaries = append(boundaries, boundary.CallName)
				}
				require.Contains(t, names, "java.lang.StringBuffer.setLength")
				require.Contains(t, names, "java.lang.StringBuffer.toString")
				require.Contains(t, boundaries, "assertEquals", "unindexed JUnit must not become a stdlib surrogate")
				for _, boundary := range calls.Boundaries {
					require.NotContains(t, []string{"setLength", "toString"}, boundary.CallName)
				}
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}

// TestStdlibBufferContentLifecycle retains partial writes, aliases and snapshots on both native stores.
// The small deterministic lifecycle remains a required correctness gate in short mode.
func TestStdlibBufferContentLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/system-call-governance/java/StringBuffers.java")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "StringBuffers.java")
			require.NoError(t, os.WriteFile(file, data, 0600))
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func(connected bool) {
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				homonym, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "bufferSourceHomonym", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, homonym.Boundaries)
				require.Len(t, homonym.Nodes, 1)
				require.Equal(t, ".BufferStandin.toString", homonym.Nodes[0].QualName)
				require.Empty(t, basetypes.ToNodeFromID(homonym.Nodes[0].ID).SystemLayer)
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				for _, tc := range []struct {
					owner, input string
					want         bool
				}{
					{"bufferAlias", "bufferSeed", connected}, {"bufferAlias", "bufferSuffix", connected},
					{"bufferIndependent", "independentSeed", false}, {"bufferBeforeMutation", "laterValue", false},
				} {
					var owner, input string
					for _, node := range nodes {
						if node.Name == tc.owner && basetypes.IsCallableNodeKind(node.Kind) {
							owner = node.ID
						}
						if node.Name == tc.input && node.Kind == basetypes.KindParam {
							input = node.ID
						}
					}
					require.NotEmpty(t, owner)
					require.NotEmpty(t, input)
					flow, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{input}, TargetIDs: []string{owner}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, MaxDepth: 24, Limit: 32}})
					require.NoError(t, err)
					require.Equal(t, tc.want, len(flow.Paths) > 0, tc.owner)
				}
				var mutation bool
				for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
					if edge.Kind == basetypes.EdgeValueFlow && edge.Meta[basetypes.MetaContentModel] == "java.stringbuffer.setlength" {
						mutation = true
						require.Equal(t, basetypes.ContentExtentPartial, edge.Meta[basetypes.MetaContentExtent])
					}
				}
				require.True(t, mutation)
			}
			check(true)
			changed := strings.Replace(string(data), "return value.toString();", "return \"fixed\";", 1)
			require.NotEqual(t, string(data), changed)
			for _, step := range []struct {
				data      []byte
				connected bool
			}{{[]byte(changed), false}, {data, true}} {
				require.NoError(t, os.WriteFile(file, step.data, 0600))
				updated, err := idx.ReindexFilesContext(t.Context(), root, []string{filepath.Base(file)})
				require.NoError(t, err)
				require.Empty(t, updated.FailedFiles)
				check(step.connected)
			}
			require.NoError(t, idx.Close())
			store = reopen()
			check(true)
		})
	}
}
