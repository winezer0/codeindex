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

// TestStdlibCharacterConversionLifecycle verifies actual conversion models, independent values and cache publication.
func TestStdlibCharacterConversionLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/system-call-governance/java/CharacterConversions.java")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "CharacterConversions.java")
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
				for _, tc := range []struct {
					owner, input, model string
					want                bool
				}{
					{"characterArray", "arrayInput", "java.string.tochararray", connected},
					{"characterText", "charInput", "java.character.tostring_char", connected},
					{"independentArray", "unusedArrayInput", "", false},
					{"independentText", "unusedCharInput", "", false},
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
					flow, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{
						SourceIDs: []string{input}, TargetIDs: []string{owner},
						FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, MaxDepth: 20, Limit: 32},
					})
					require.NoError(t, err)
					require.Equal(t, tc.want, len(flow.Paths) > 0, "%s: gaps=%v", tc.owner, flow.Gaps)
					modeled := false
					for _, path := range flow.Paths {
						for _, edge := range path.Edges {
							modeled = modeled || edge.Meta[basetypes.MetaContentModel] == tc.model && tc.model != ""
						}
					}
					require.Equal(t, tc.want, modeled, "%s: expected exact conversion provenance", tc.owner)
				}
				for _, owner := range []string{"invalidArray", "invalidText"} {
					calls, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: owner, Depth: 1})
					require.NoError(t, err)
					require.Empty(t, calls.Nodes)
					require.Len(t, calls.Boundaries, 1)
				}
				calls, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "sourceArray", Depth: 1})
				require.NoError(t, err)
				require.Empty(t, calls.Boundaries)
				require.Len(t, calls.Nodes, 1)
				require.Equal(t, "service.CharacterStandin.toCharArray", calls.Nodes[0].QualName)
			}
			check(true)
			changed := strings.ReplaceAll(string(data), "return arrayInput.toCharArray();", "return null;")
			changed = strings.ReplaceAll(changed, "return Character.toString(charInput);", `return "fixed";`)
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
			require.NoError(t, idx.Close())
			store = reopen()
			check(true)
		})
	}
}
