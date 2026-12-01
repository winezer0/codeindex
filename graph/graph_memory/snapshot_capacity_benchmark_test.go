package graph_memory

import (
	"context"
	"runtime"
	"testing"
)

// BenchmarkReadSnapshotCapacity measures the full indexed read snapshot on several graph shapes.
func BenchmarkReadSnapshotCapacity(b *testing.B) {
	for _, fixture := range []struct {
		name         string
		nodes, edges int
	}{{"empty", 0, 0}, {"small", 16, 32}, {"spread", 4096, 8192}, {"node-heavy", 8192, 64}, {"edge-dense", 64, 8192}} {
		b.Run(fixture.name, func(b *testing.B) {
			graph := persistedDedupCloneGraph(b, fixture.name, fixture.nodes, fixture.edges)
			ctx := context.Background()
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				snapshot, err := graph.cloneIndexedReadSnapshot(ctx)
				if err != nil {
					b.Fatal(err)
				}
				runtime.KeepAlive(snapshot)
			}
		})
	}
}
