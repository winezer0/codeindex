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

// TestStdlibPathConversionLifecycle gates model continuity, negative controls and publication invalidation.
// The small deterministic Memory/SQLite lifecycle is a required correctness gate in short mode.
func TestStdlibPathConversionLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/system-call-governance/java/PathConversions.java")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "PathConversions.java")
			require.NoError(t, os.WriteFile(file, data, 0600))
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func(wantFlow bool) {
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				calls, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governPathConversions", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, calls.Boundaries)
				var names []string
				for _, node := range calls.Nodes {
					names = append(names, node.QualName)
				}
				require.ElementsMatch(t, []string{"java.nio.file.Paths.get", "java.nio.file.Path.toAbsolutePath", "java.nio.file.Path.toUri", "java.net.URI.toURL", "java.net.URL.toString"}, names)
				invalid, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governPathInvalid", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, invalid.Nodes)
				require.Len(t, invalid.Boundaries, 1)
				homonym, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governPathSourceHomonym", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, homonym.Boundaries)
				require.Len(t, homonym.Nodes, 1)
				require.Equal(t, "service.CustomPath.toAbsolutePath", homonym.Nodes[0].QualName)
				invalidURL, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governURLInvalid", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, invalidURL.Nodes)
				require.Len(t, invalidURL.Boundaries, 1)
				homonymURL, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governURLSourceHomonym", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, homonymURL.Boundaries)
				require.Len(t, homonymURL.Nodes, 1)
				require.Equal(t, "service.CustomURL.toString", homonymURL.Nodes[0].QualName)
				var owner, source string
				for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
					if node.Name == "governPathConversions" && basetypes.IsCallableNodeKind(node.Kind) {
						owner = node.ID
					}
					if node.Name == "value" && node.Kind == basetypes.KindParam && node.StartLine == 8 {
						source = node.ID
					}
				}
				require.NotEmpty(t, source)
				flow, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{owner}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 20, Limit: 32, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeValueFlow}}})
				require.NoError(t, err)
				if !wantFlow {
					require.Empty(t, flow.Paths)
				}
				var complete bool
				for _, path := range flow.Paths {
					models := map[string]bool{}
					for _, edge := range path.Edges {
						if model, ok := edge.Meta[basetypes.MetaContentModel].(string); ok {
							models[model] = true
						}
					}
					complete = complete || models["java.paths.get"] && models["java.path.to_absolute_path"] && models["java.path.to_uri"] && models["java.uri.to_url"] && models["java.url.to_string"]
				}
				require.Equal(t, wantFlow, complete)
				var urlResult bool
				for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
					if edge.Kind == basetypes.EdgeReturnsTo && edge.From != "" && basetypes.ToNodeFromID(edge.From).TypeName == "URL" {
						urlResult = true
						require.NotEqual(t, true, edge.Meta[basetypes.MetaIndependentReturn], "custom protocol handlers remain opaque")
					}
				}
				require.True(t, urlResult)
			}
			check(true)
			changed := strings.Replace(string(data), "Paths.get(value)", "Paths.get(\"fixed\")", 1)
			require.NotEqual(t, string(data), changed)
			for _, step := range []struct {
				data []byte
				flow bool
			}{{[]byte(changed), false}, {data, true}} {
				require.NoError(t, os.WriteFile(file, step.data, 0600))
				updated, err := idx.ReindexFilesContext(t.Context(), root, []string{filepath.Base(file)})
				require.NoError(t, err)
				require.Empty(t, updated.FailedFiles)
				check(step.flow)
			}
			require.NoError(t, os.Remove(file))
			deleted, err := idx.ReindexFilesContext(t.Context(), root, []string{filepath.Base(file)})
			require.NoError(t, err)
			require.Empty(t, deleted.FailedFiles)
			for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
				require.NotEqual(t, "governPathConversions", node.Name)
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
