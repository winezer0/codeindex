package graph_sqlite

import (
	"context"
	"strconv"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// BenchmarkShadowBatchSizes compares prepared-statement shadow batches in one SQLite transaction.
func BenchmarkShadowBatchSizes(b *testing.B) {
	for _, size := range []int{10_000, 50_000, 100_000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			nodes, edges := shadowBenchmarkRows(size)
			b.ReportMetric(float64(len(nodes)), "nodes/op")
			b.ReportMetric(float64(len(edges)), "edges/op")
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				store, err := Open(":memory:")
				if err != nil {
					b.Fatal(err)
				}
				store.BeginShadowLoadContext(context.Background())
				if err := store.AddShadowBatchContext(context.Background(), nodes, nil); err != nil {
					_ = store.Close()
					b.Fatal(err)
				}
				if err := store.AddShadowBatchContext(context.Background(), nil, edges); err != nil {
					_ = store.Close()
					b.Fatal(err)
				}
				if err := store.FinishShadowLoadContext(context.Background()); err != nil {
					_ = store.Close()
					b.Fatal(err)
				}
				if err := store.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// shadowBenchmarkRows creates deterministic node and edge rows for the batch benchmark.
func shadowBenchmarkRows(size int) ([]*basetypes.Node, []*basetypes.Edge) {
	nodes := make([]*basetypes.Node, size)
	edges := make([]*basetypes.Edge, size-1)
	for i := 0; i < size; i++ {
		id := "node-" + strconv.Itoa(i)
		nodes[i] = &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id, FilePath: "benchmark.go"}
		if i == 0 {
			continue
		}
		edges[i-1] = &basetypes.Edge{From: "node-" + strconv.Itoa(i-1), To: id, Kind: basetypes.EdgeCalls, SourceFile: "benchmark.go", Line: i}
	}
	return nodes, edges
}
