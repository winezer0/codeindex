package dataflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestEngineFindPaths 验证多源多目标查询、去重、排序和有界状态。
func TestEngineFindPaths(t *testing.T) {
	tests := []struct {
		name       string
		sources    []string
		targets    []string
		query      Query
		wantPaths  [][]string
		wantReason string
		wantEdges  int
	}{
		{
			name: "multiple sources and targets", sources: []string{"S2", "S1", "S1"}, targets: []string{"T2", "T1", "T1"},
			wantPaths: [][]string{{"S1", "A", "T1"}, {"S1", "B", "T2"}, {"S2", "B", "T2"}}, wantEdges: 6,
		},
		{
			name: "path limit", sources: []string{"S1"}, targets: []string{"T1", "T2"},
			query: Query{Limit: 1}, wantPaths: [][]string{{"S1", "A", "T1"}}, wantReason: "limit",
		},
		{
			name: "scan budget", sources: []string{"S1"}, targets: []string{"T2"},
			query: Query{ScanBudget: 1}, wantReason: "scan_budget", wantEdges: 1,
		},
		{
			name: "depth bound", sources: []string{"S1"}, targets: []string{"T1"},
			query: Query{MaxDepth: 1}, wantReason: "max_depth", wantEdges: 4,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine := newPathTestEngine()
			query := test.query
			query.SourceIDs = test.sources
			query.TargetIDs = test.targets
			result := mustFindPaths(t, engine, query)
			assert.Equal(t, test.wantPaths, pathIDs(result.Paths))
			assert.Equal(t, test.wantReason, result.TruncationReason)
			assert.Equal(t, test.wantReason != "", result.Truncated)
			if test.wantEdges > 0 {
				assert.Equal(t, test.wantEdges, result.ScannedEdges)
			}
			assert.GreaterOrEqual(t, result.ScannedNodes, 1)
		})
	}
}

// TestEngineFindPathsPreservesDistinctEdgeEvidence 验证相同节点序列的不同边类型不会被去重。
func TestEngineFindPathsPreservesDistinctEdgeEvidence(t *testing.T) {
	graph := newGraphWithNodes("S", "T")
	addEdge(graph, basetypes.EdgeValueFlow, "S", "T")
	addEdge(graph, basetypes.EdgeArgOf, "S", "T")
	result := mustFindPaths(t, New(graph), Query{SourceIDs: []string{"S"}, TargetIDs: []string{"T"}})
	require.Len(t, result.Paths, 2)
	assert.Equal(t, basetypes.EdgeKind(basetypes.EdgeArgOf), basetypes.EdgeKind(result.Paths[0].Edges[0].Kind))
	assert.Equal(t, basetypes.EdgeKind(basetypes.EdgeValueFlow), basetypes.EdgeKind(result.Paths[1].Edges[0].Kind))
}

// TestEngineFindPathsPreservesViaEvidence 验证路径保留底层边的解析机制证据。
func TestEngineFindPathsPreservesViaEvidence(t *testing.T) {
	graph := newGraphWithNodes("S", "T")
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: "S", To: "T", Kind: basetypes.EdgeArgOf,
		SourceFile: "test.go", Origin: basetypes.OriginASTResolved, Vias: []string{basetypes.ViaGRPCStub},
	})
	result := mustFindPaths(t, New(graph), Query{SourceIDs: []string{"S"}, TargetIDs: []string{"T"}})
	require.Len(t, result.Paths, 1)
	assert.Equal(t, []string{basetypes.ViaGRPCStub}, result.Paths[0].Edges[0].Vias)
}

// TestEngineFindPathsRejectsMissingNodes 验证查询不会为不存在的节点生成零跳路径。
func TestEngineFindPathsRejectsMissingNodes(t *testing.T) {
	result := mustFindPaths(t, newPathTestEngine(), Query{
		SourceIDs: []string{"missing"}, TargetIDs: []string{"missing"},
	})
	assert.Nil(t, result.Paths)
	assert.Zero(t, result.ScannedNodes)
	assert.Zero(t, result.ScannedEdges)
}

// TestEngineFindPathsAcceptsUnresolvedEdgeEndpoints verifies query-only boundaries remain traversable.
func TestEngineFindPathsAcceptsUnresolvedEdgeEndpoints(t *testing.T) {
	graph := newGraphWithNodes("local")
	addEdge(graph, basetypes.EdgeReturnsTo, "unresolved-source", "local")
	addEdge(graph, basetypes.EdgeArgOf, "local", "unresolved-sink")
	result := mustFindPaths(t, New(graph), Query{SourceIDs: []string{"unresolved-source"}, TargetIDs: []string{"unresolved-sink"}})
	assert.Equal(t, [][]string{{"unresolved-source", "local", "unresolved-sink"}}, pathIDs(result.Paths))
}
func newPathTestEngine() *Engine {
	graph := newGraphWithNodes("S1", "S2", "A", "B", "T1", "T2")
	addEdge(graph, basetypes.EdgeValueFlow, "S1", "A")
	addEdge(graph, basetypes.EdgeValueFlow, "A", "T1")
	addEdge(graph, basetypes.EdgeValueFlow, "S1", "B")
	addEdge(graph, basetypes.EdgeArgOf, "S2", "B")
	addEdge(graph, basetypes.EdgeReturnsTo, "B", "T2")
	return New(graph)
}
func pathIDs(paths []Path) [][]string {
	if len(paths) == 0 {
		return nil
	}
	out := make([][]string, 0, len(paths))
	for _, path := range paths {
		out = append(out, path.IDs)
	}
	return out
}
