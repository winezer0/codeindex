package graph_sqlite

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/winezer0/parser/basetypes"
)

// BenchmarkFileBackedShadowBuild measures a new index and its closed SQLite file.
func BenchmarkFileBackedShadowBuild(b *testing.B) {
	const nodeCount = 10_000
	nodes, edges := shadowBenchmarkRows(nodeCount)
	directory := b.TempDir()
	latencies := make([]time.Duration, b.N)
	var totalBytes int64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		filename := filepath.Join(directory, strconv.Itoa(i)+".sqlite")
		start := time.Now()
		store, err := Open(filename)
		if err != nil {
			b.Fatal(err)
		}
		func() {
			defer func() {
				if err := store.Close(); err != nil {
					b.Fatal(err)
				}
			}()
			if err := store.BeginShadowLoadContext(b.Context()); err != nil {
				b.Fatal(err)
			}
			if err := store.AddShadowBatchContext(b.Context(), nodes, nil); err != nil {
				b.Fatal(err)
			}
			if err := store.AddShadowBatchContext(b.Context(), nil, edges); err != nil {
				b.Fatal(err)
			}
			if err := store.FinishShadowLoadContext(b.Context()); err != nil {
				b.Fatal(err)
			}
		}()
		latencies[i] = time.Since(start)
		b.StopTimer()
		file, err := os.Stat(filename)
		if err != nil {
			b.Fatal(err)
		}
		totalBytes += file.Size()
		if err := os.Remove(filename); err != nil {
			b.Fatal(err)
		}
		if i+1 < b.N {
			b.StartTimer()
		}
	}
	slices.Sort(latencies)
	b.ReportMetric(float64(totalBytes)/float64(b.N), "sqlite-B/index")
	b.ReportMetric(float64(latencies[(len(latencies)+1)/2-1].Nanoseconds()), "p50-ns/op")
	b.ReportMetric(float64(latencies[(len(latencies)*95+99)/100-1].Nanoseconds()), "p95-ns/op")
}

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
