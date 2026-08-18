package graphquery

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// BenchmarkQueryRelationSelectors compares exact-kind filtering with family expansion.
func BenchmarkQueryRelationSelectors(b *testing.B) {
	graph := benchmarkQueryGraph()
	engine := newContextQueryEngine(graph)
	benchmarks := []struct {
		name   string
		policy Policy
	}{
		{
			name: "exact_kind",
			policy: Policy{
				AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
				MaxDepth:     10, MaxPaths: 100, MaxFanout: 8, MaxStates: 10000,
			},
		},
		{
			name: "relation_family",
			policy: Policy{
				AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationExecution},
				MaxDepth:        10, MaxPaths: 100, MaxFanout: 8, MaxStates: 10000,
			},
		},
	}
	for _, benchmark := range benchmarks {
		b.Run(benchmark.name, func(b *testing.B) {
			b.ReportAllocs()
			ctx := context.Background()
			for i := 0; i < b.N; i++ {
				result, err := engine.QueryContext(ctx, QueryRequest{
					Starts: []string{"node-0"}, Direction: DirectionForward, Policy: benchmark.policy,
				})
				if err != nil {
					b.Fatal(err)
				}
				if len(result.Paths) == 0 {
					b.Fatal("query returned no path")
				}
			}
		})
	}
}

func benchmarkQueryGraph() *graph_memory.Graph {
	graph := graph_memory.New()
	for layer := 0; layer < 10; layer++ {
		for branch := 0; branch < 4; branch++ {
			id := fmt.Sprintf("node-%d-%d", layer, branch)
			if layer == 0 && branch == 0 {
				id = "node-0"
			}
			graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
		}
	}
	for layer := 0; layer < 9; layer++ {
		for branch := 0; branch < 4; branch++ {
			from := fmt.Sprintf("node-%d-%d", layer, branch)
			if layer == 0 && branch == 0 {
				from = "node-0"
			}
			for next := 0; next < 4; next++ {
				to := fmt.Sprintf("node-%d-%d", layer+1, next)
				graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
			}
		}
	}
	return graph
}
