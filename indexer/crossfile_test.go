package indexer_test

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexCrossFileGoFixture verifies common cross-file Go call-chain shapes.
func TestIndexCrossFileGoFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file indexer fixture in short mode")
	}
	fixture := crossFileFixturePath(t)
	idx, graph := NewIndexerForTest(t, DefaultConfig())
	defer idx.Close()

	result, err := idx.IndexCtx(t.Context(), fixture)
	require.NoError(t, err)
	require.Greater(t, result.FileCount, 5)

	entries := findNodes(graph, "Handle")
	require.Len(t, entries, 1)
	entry := entries[0]

	cases := []struct {
		name string
		from string
		to   string
	}{
		{name: "cross file function", from: "handlers.Handle", to: "services.Execute"},
		{name: "cross file receiver method", from: "handlers.Handle", to: "services.Service.run"},
		{name: "stdlib factory receiver method", from: "handlers.Handle", to: "database/sql.DB.QueryContext"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.True(t, hasCallPath(graph, entry.QualName, tc.to), "expected call path %s -> %s", tc.from, tc.to)
		})
	}
	for _, test := range []struct{ importPath, symbol string }{{importPath: "os/exec", symbol: "Command"}} {
		assert.True(t, hasCallBoundary(graph, entry.ID, test.importPath, test.symbol), "expected standard-library call boundary %s.%s", test.importPath, test.symbol)
	}

	t.Run("returns_to", func(t *testing.T) {
		assert.True(t, hasReturnsTo(graph, "input.FromRequest", "handlers.value"))
	})
	t.Run("value flow into cross-file calls", func(t *testing.T) {
		assert.True(t, hasArgOfToPackage(graph, "handlers.value", "services"))
	})
	t.Run("interface dispatch status", func(t *testing.T) {
		if !hasCallPath(graph, "services.RunWithInterface", "services.ShellRunner.Run") {
			t.Log("interface dispatch remains unresolved in the current Go resolver")
		}
	})
}

func hasCallBoundary(graph graph_store.Store, fromID, importPath, symbol string) bool {
	queue := []string{fromID}
	visited := map[string]bool{fromID: true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, edge := range graph_testutil.OutEdgesNoT(context.Background(), graph, current) {
			if edge == nil || edge.Kind != basetypes.EdgeCalls {
				continue
			}
			target := basetypes.ParseToNode(edge.To)
			name := target.Name
			if target.Method != "" {
				name = target.Method
			}
			if target.PkgName == importPath && name == symbol && target.IsResolved {
				return true
			}
			if !basetypes.IsUnresolvedTarget(edge.To) && !visited[edge.To] {
				visited[edge.To] = true
				queue = append(queue, edge.To)
			}
		}
	}
	return false
}

func crossFileFixturePath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Join(filepath.Dir(file), "..", "testdata/crossfile")
}

func findNodes(graph graph_store.Store, name string) []*basetypes.Node {
	var nodes []*basetypes.Node
	for _, node := range graph_testutil.AllNodesNoT(context.Background(), graph) {
		if node != nil && node.Name == name {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

func hasCallPath(graph graph_store.Store, fromQualName, toQualName string) bool {
	from := graph_testutil.NodeByQualNameNoT(context.Background(), graph, fromQualName)
	to := graph_testutil.NodeByQualNameNoT(context.Background(), graph, toQualName)
	if from == nil || to == nil {
		return false
	}
	queue := []string{from.ID}
	visited := map[string]bool{from.ID: true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, edge := range graph_testutil.OutEdgesNoT(context.Background(), graph, current) {
			if edge == nil || edge.Kind != basetypes.EdgeCalls || visited[edge.To] {
				continue
			}
			if edge.To == to.ID {
				return true
			}
			visited[edge.To] = true
			queue = append(queue, edge.To)
		}
	}
	return false
}

func hasReturnsTo(graph graph_store.Store, fromSymbol, toQualName string) bool {
	target := graph_testutil.NodeByQualNameNoT(context.Background(), graph, toQualName)
	if target == nil {
		return false
	}
	for _, edge := range graph_testutil.AllEdgesNoT(context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || edge.To != target.ID {
			continue
		}
		symbol := fromSymbol[strings.LastIndex(fromSymbol, ".")+1:]
		target := basetypes.ParseUnifiedNodeID(edge.From)
		if target.Name == symbol || target.Method == symbol {
			return true
		}
	}
	return false
}

func hasArgOfToPackage(graph graph_store.Store, fromQualName, packageName string) bool {
	from := graph_testutil.NodeByQualNameNoT(context.Background(), graph, fromQualName)
	if from == nil {
		return false
	}
	for _, edge := range graph_testutil.OutEdgesNoT(context.Background(), graph, from.ID) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		target := graph_testutil.NodeNoT(context.Background(), graph, edge.To)
		if target != nil && target.PkgName == packageName {
			return true
		}
	}
	return false
}
