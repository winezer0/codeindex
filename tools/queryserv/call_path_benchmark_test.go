package queryserv

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func BenchmarkFlowCallBackends(b *testing.B) {
	const nodeCount = 64
	for _, backend := range []string{"memory", "sqlite"} {
		b.Run(backend, func(b *testing.B) {
			store := benchmarkCallPathStore(b, backend, nodeCount)
			service, err := NewService(store)
			if err != nil {
				b.Fatalf("NewService: %v", err)
			}
			req := toolscontract.FlowPathRequest{
				SourceIDs: []string{benchmarkScopedNodeID("node-0")},
				TargetIDs: []string{benchmarkScopedNodeID("node-63")},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
					MaxDepth:   nodeCount - 1,
					Limit:      1,
					ScanBudget: 10000,
				},
			}
			var result toolscontract.FlowPathResult
			latencies := make([]time.Duration, b.N)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				start := time.Now()
				result, err = service.QueryFlowPaths(context.Background(), req)
				latencies[i] = time.Since(start)
				if err != nil || len(result.Paths) != 1 {
					b.Fatalf("TraceCallPath() = %+v, %v", result, err)
				}
			}
			b.StopTimer()
			slices.Sort(latencies)
			b.ReportMetric(float64(latencies[(len(latencies)-1)*50/100].Nanoseconds()), "p50-ns/op")
			b.ReportMetric(float64(latencies[(len(latencies)-1)*95/100].Nanoseconds()), "p95-ns/op")
			b.ReportMetric(float64(result.ScannedNodes), "scanned_nodes/op")
			b.ReportMetric(float64(result.ScannedEdges), "scanned_edges/op")
		})
	}
}
func BenchmarkFlowCallBackendShapes(b *testing.B) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, scenario := range []string{"high_fanout_reachable", "high_fanout_unreachable", "unbalanced_frontiers"} {
			backend, scenario := backend, scenario
			b.Run(backend+"/"+scenario, func(b *testing.B) {
				nodes, edges, maxDepth := benchmarkBackendShape(scenario)
				store := benchmarkBackendStore(b, backend, nodes, edges)
				service, err := NewService(store)
				if err != nil {
					b.Fatalf("NewService: %v", err)
				}
				req := toolscontract.FlowPathRequest{
					SourceIDs: []string{nodes[0].ID},
					TargetIDs: []string{nodes[1].ID},
					FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
						MaxDepth:   maxDepth,
						Limit:      1,
						ScanBudget: 10000,
					},
				}
				var result toolscontract.FlowPathResult
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					result, err = service.QueryFlowPaths(context.Background(), req)
					if err != nil {
						b.Fatalf("TraceCallPath() = %+v, %v", result, err)
					}
				}
				b.ReportMetric(float64(result.ScannedNodes), "scanned_nodes/op")
				b.ReportMetric(float64(result.ScannedEdges), "scanned_edges/op")
			})
		}
	}
}
func TestFlowCallBackendScanBaselines(t *testing.T) {
	tests := []struct {
		name      string
		wantPaths int
		wantNodes int
		wantEdges int
	}{
		{name: "high_fanout_reachable", wantPaths: 1, wantNodes: 102, wantEdges: 257},
		{name: "high_fanout_unreachable", wantPaths: 0, wantNodes: 101, wantEdges: 256},
		{name: "unbalanced_frontiers", wantPaths: 1, wantNodes: 3, wantEdges: 2},
	}
	for _, backend := range []string{"memory", "sqlite"} {
		for _, test := range tests {
			backend, test := backend, test
			t.Run(backend+"/"+test.name, func(t *testing.T) {
				nodes, edges, maxDepth := benchmarkBackendShape(test.name)
				service, err := NewService(benchmarkBackendStore(t, backend, nodes, edges))
				if err != nil {
					t.Fatalf("NewService: %v", err)
				}
				result, err := service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
					SourceIDs: []string{nodes[0].ID},
					TargetIDs: []string{nodes[1].ID},
					FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
						MaxDepth:   maxDepth,
						Limit:      1,
						ScanBudget: 10000,
					},
				})
				if err != nil {
					t.Fatalf("TraceCallPath: %v", err)
				}
				if len(result.Paths) != test.wantPaths || result.ScannedNodes != test.wantNodes || result.ScannedEdges != test.wantEdges {
					t.Fatalf("result = %+v, want paths=%d nodes=%d edges=%d", result, test.wantPaths, test.wantNodes, test.wantEdges)
				}
			})
		}
	}
}
func benchmarkCallPathStore(b testing.TB, backend string, count int) graph_store.ContextReader {
	b.Helper()
	nodes := make([]*basetypes.Node, 0, count)
	edges := make([]*basetypes.Edge, 0, count-1)
	for i := 0; i < count; i++ {
		id := "node-" + strconv.Itoa(i)
		nodes = append(nodes, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
		if i > 0 {
			edges = append(edges, &basetypes.Edge{From: "node-" + strconv.Itoa(i-1), To: id, Kind: basetypes.EdgeCalls})
		}
	}
	return benchmarkBackendStore(b, backend, nodes, edges)
}
func benchmarkBackendStore(b testing.TB, backend string, nodes []*basetypes.Node, edges []*basetypes.Edge) graph_store.ContextReader {
	b.Helper()
	applyQuerySQLiteScope(b, nodes, edges)
	if backend == "memory" {
		store := graph_memory.New()
		store.AddBatchContext(context.Background(), nodes, edges)
		return store
	}
	store, err := graph_sqlite.Open(filepath.Join(b.TempDir(), "call-path.sqlite"))
	if err != nil {
		b.Fatalf("Open SQLite: %v", err)
	}
	b.Cleanup(func() { _ = store.Close() })
	registerQuerySQLiteContract(b, store)
	store.AddBatchContext(context.Background(), nodes, edges)
	return store
}
func benchmarkScopedNodeID(id string) string {
	node := &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id,
		WorkspaceID: "workspace-query", RepoPrefix: "repo-query", ProjectID: "."}
	scopeID, err := scope.BuildScopeID(node.WorkspaceID, node.RepoPrefix, node.ProjectID)
	if err != nil {
		panic(err)
	}
	node.ScopeID = scopeID
	return node.InitNodeID()
}
func benchmarkBackendShape(scenario string) ([]*basetypes.Node, []*basetypes.Edge, int) {
	nodes := []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction},
		{ID: "target", Kind: basetypes.KindFunction},
	}
	edges := make([]*basetypes.Edge, 0, 300)
	switch scenario {
	case "high_fanout_reachable", "high_fanout_unreachable":
		for i := 0; i < 256; i++ {
			branch := "branch-" + strconv.Itoa(i)
			nodes = append(nodes, &basetypes.Node{ID: branch, Kind: basetypes.KindFunction})
			edges = append(edges, &basetypes.Edge{From: "source", To: branch, Kind: basetypes.EdgeCalls})
		}
		if scenario == "high_fanout_reachable" {
			edges = append(edges, &basetypes.Edge{From: "branch-0", To: "target", Kind: basetypes.EdgeCalls})
		}
	case "unbalanced_frontiers":
		nodes = append(nodes, &basetypes.Node{ID: "middle", Kind: basetypes.KindFunction})
		edges = append(edges,
			&basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls},
			&basetypes.Edge{From: "middle", To: "target", Kind: basetypes.EdgeCalls},
		)
		for i := 0; i < 256; i++ {
			id := "noise-" + strconv.Itoa(i)
			nodes = append(nodes, &basetypes.Node{ID: id, Kind: basetypes.KindFunction})
			edges = append(edges, &basetypes.Edge{From: id, To: "target", Kind: basetypes.EdgeCalls})
		}
	}
	return nodes, edges, 2
}
