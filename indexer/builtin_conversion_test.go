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

// TestBuiltinConversionLifecycle gates conservative content models and native publication invalidation.
// This small deterministic Memory/SQLite regression remains a correctness gate in short mode.
func TestBuiltinConversionLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/system-call-governance/python/conversions.py")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "conversions.py")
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
					{"encode_content", "encode_seed", "python.str.encode", connected},
					{"decode_content", "decode_seed", "python.bytes.decode", true},
					{"decode_buffer", "buffer_seed", "python.bytearray.decode", true},
					{"independent_content", "discarded_seed", "", false},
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
					var modeled bool
					for _, path := range flow.Paths {
						for _, edge := range path.Edges {
							if edge.Meta[basetypes.MetaContentModel] == tc.model {
								modeled = true
								require.NotEqual(t, true, edge.Meta[basetypes.MetaIndependentReturn], "custom codec/error-handler effects remain opaque")
							}
						}
					}
					require.Equal(t, tc.want, modeled, tc.model)
				}
			}
			check(true)
			changed := strings.Replace(string(data), "return encode_seed.encode()", "return b\"fixed\"", 1)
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
