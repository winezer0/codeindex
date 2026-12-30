package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestSystemReceiverCatalogBoundary checks native type facts through the public query.
func TestSystemReceiverCatalogBoundary(t *testing.T) {
	for _, tc := range []struct{ name, file, source, target, boundary string }{
		{"python str", "service.py", "def inspect(value: str):\n return value.strip()\n", "str.strip", ""},
		{"python local str", "service.py", "class str:\n pass\ndef inspect(value: str):\n return value.strip()\n", "", "strip"},
		{"python imported str", "service.py", "from vendor import str\ndef inspect(value: str):\n return value.strip()\n", "", "strip"},
		{"python qualified str", "service.py", "import vendor\ndef inspect(value: vendor.str):\n return value.strip()\n", "", "strip"},
		{"rust vector", "service.rs", "fn inspect(value: Vec<u8>) -> usize { value.len() }", "alloc::vec.Vec.len", ""},
		{"rust local vector", "service.rs", "struct Vec<T> {value:T} fn inspect(value: Vec<u8>) -> usize { value.len() }", "", "len"},
		{"rust option", "service.rs", "struct Item {} impl Item { fn len(&self)->usize {0} } fn inspect(value:Option<Item>) {value.len();}", "", "len"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableSemanticPhase, cfg.EnableGoAnalysis, cfg.EnableStdlibCallableFallback = false, false, false
			graph, _, _ := IndexFixture(t, NewRepoFixture().AddFile(tc.file, tc.source), cfg)
			service, err := queryserv.NewService(graph)
			require.NoError(t, err)
			result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "inspect", Depth: 1})
			require.NoError(t, err)
			if tc.target == "" {
				require.Empty(t, result.Nodes)
				require.Len(t, result.Boundaries, 1)
				require.Equal(t, tc.boundary, result.Boundaries[0].CallName)
				return
			}
			require.Empty(t, result.Boundaries)
			require.Len(t, result.Nodes, 1)
			require.Equal(t, tc.target, result.Nodes[0].QualName)
			require.Empty(t, result.Nodes[0].FilePath)
			require.Len(t, result.Edges, 1)
			require.Equal(t, basetypes.OriginASTResolved, result.Edges[0].Origin)
		})
	}
}
