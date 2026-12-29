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

// TestStdlibFileConversionLifecycle preserves uncertain path contents through actual typed calls and store publication.
func TestStdlibFileConversionLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/system-call-governance/java/FileConversions.java")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "FileConversions.java")
			require.NoError(t, os.WriteFile(file, data, 0600))
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func(connected bool) {
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				for _, tc := range []struct{ owner, source, method, model string }{
					{"governFilePath", "pathValue", "toPath", "java.file.to_path"},
					{"governFileText", "textValue", "toString", "java.file.to_string"},
				} {
					calls, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: tc.owner, Depth: 1})
					require.NoError(t, err)
					require.Empty(t, calls.Boundaries)
					if connected {
						var names []string
						for _, node := range calls.Nodes {
							names = append(names, node.QualName)
						}
						require.ElementsMatch(t, []string{"java.io.File.getAbsoluteFile", "java.io.File." + tc.method}, names)
					}
					var owner, source string
					for _, node := range nodes {
						if node.Name == tc.owner && basetypes.IsCallableNodeKind(node.Kind) {
							owner = node.ID
						}
						if node.Name == tc.source && node.Kind == basetypes.KindParam {
							source = node.ID
						}
					}
					require.NotEmpty(t, owner)
					require.NotEmpty(t, source)
					flow, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{owner},
						FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, MaxDepth: 20, Limit: 32}})
					require.NoError(t, err)
					require.Equal(t, connected, len(flow.Paths) > 0, "%s", tc.owner)
					var modeled bool
					for _, path := range flow.Paths {
						models, candidate := map[string]bool{}, false
						for _, edge := range path.Edges {
							if model, ok := edge.Meta[basetypes.MetaContentModel].(string); ok {
								models[model] = true
							}
							candidate = candidate || edge.Meta[basetypes.MetaValueProof] == basetypes.ValueProofCandidate
						}
						modeled = modeled || models["java.file.absolute_file"] && models[tc.model]
						require.True(t, candidate, "environmental and overridable behavior cannot establish complete path content")
					}
					require.Equal(t, connected, modeled)
				}
				invalid, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governFileInvalid", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, invalid.Nodes)
				require.Len(t, invalid.Boundaries, 1)
				homonym, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governFileHomonym", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, homonym.Boundaries)
				require.Len(t, homonym.Nodes, 1)
				require.Equal(t, "service.CustomFile.toString", homonym.Nodes[0].QualName)
			}
			check(true)
			changed := strings.ReplaceAll(string(data), "return pathValue.getAbsoluteFile().toPath();", "return null;")
			changed = strings.ReplaceAll(changed, "return textValue.getAbsoluteFile().toString();", "return null;")
			for _, step := range []struct {
				source    []byte
				connected bool
			}{{[]byte(changed), false}, {data, true}} {
				require.NoError(t, os.WriteFile(file, step.source, 0600))
				updated, err := idx.ReindexFilesContext(t.Context(), root, []string{filepath.Base(file)})
				require.NoError(t, err)
				require.Empty(t, updated.FailedFiles)
				check(step.connected)
			}
			require.NoError(t, os.Remove(file))
			deleted, err := idx.ReindexFilesContext(t.Context(), root, []string{filepath.Base(file)})
			require.NoError(t, err)
			require.Empty(t, deleted.FailedFiles)
			for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
				require.NotEqual(t, "governFilePath", node.Name)
			}
			require.NoError(t, os.WriteFile(file, data, 0600))
			restored, err := idx.ReindexFilesContext(t.Context(), root, []string{filepath.Base(file)})
			require.NoError(t, err)
			require.Empty(t, restored.FailedFiles)
			check(true)
			require.NoError(t, idx.Close())
			store = reopen()
			check(true)
		})
	}
}
