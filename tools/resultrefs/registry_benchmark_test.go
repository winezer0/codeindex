package resultrefs

import (
	"context"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// BenchmarkResultReferenceLifecycle measures bounded lookup and publication
// while the graph itself remains outside the result store.
func BenchmarkResultReferenceLifecycle(b *testing.B) {
	const history, batch = 1024, 16
	ctx := b.Context()
	file := filepath.Join(b.TempDir(), "results.sqlite")
	limits := Limits{Entries: history * 8, IdentityBytes: 32 << 20, Retention: time.Hour}
	registry, err := Open(ctx, file, limits)
	require.NoError(b, err)
	b.Cleanup(func() { require.NoError(b, registry.Close()) })
	paths := make([]toolscontract.GraphPath, history)
	for i := range paths {
		paths[i] = benchmarkPathAt(i + 1)
	}
	published, err := registry.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: paths})
	require.NoError(b, err)
	request := toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: paths[history-batch:]}
	lookups := make([]toolscontract.ReferenceLookup, 0, batch)
	for _, binding := range published.Paths[history-batch:] {
		lookups = append(lookups, toolscontract.ReferenceLookup{Kind: shortref.Path, Reference: binding.Reference})
	}
	scope := lookups[0].Reference.Scope
	b.Run("republish16", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := registry.PublishResultRefs(ctx, request)
			if err != nil || len(got.Paths) != batch || got.Paths[0].Reference != lookups[0].Reference {
				b.Fatalf("reused publication returned %d records: %v", len(got.Paths), err)
			}
		}
	})
	b.Run("resolve16", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := checkReferenceBatch(registry, ctx, scope, lookups); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("parallelResolve16", func(b *testing.B) {
		latencies := make([]time.Duration, b.N)
		var next atomic.Int64
		before := registry.db.Stats()
		b.ReportAllocs()
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				index := next.Add(1) - 1
				started := time.Now()
				if err := checkReferenceBatch(registry, ctx, scope, lookups); err != nil {
					b.Error(err)
					return
				}
				latencies[index] = time.Since(started)
			}
		})
		b.StopTimer()
		after := registry.db.Stats()
		b.ReportMetric(float64(after.WaitCount-before.WaitCount)/float64(b.N), "pool-waits/op")
		b.ReportMetric(float64((after.WaitDuration-before.WaitDuration).Nanoseconds())/float64(b.N), "pool-wait-ns/op")
		reportReferenceBenchmarkLatency(b, latencies)
	})
	b.Run("openAndResolve16", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			reader, err := Open(ctx, file, limits)
			if err != nil {
				b.Fatal(err)
			}
			lookupErr := checkReferenceBatch(reader, ctx, scope, lookups)
			require.NoError(b, reader.Close())
			require.NoError(b, lookupErr)
		}
	})
}

// BenchmarkResultReferenceMixedPublish measures adding one new path beside fifteen existing paths.
func BenchmarkResultReferenceMixedPublish(b *testing.B) {
	const history, batch = 1024, 16
	ctx := b.Context()
	registry, err := Open(ctx, filepath.Join(b.TempDir(), "results.sqlite"), Limits{
		Entries: int64(history + b.N), IdentityBytes: int64(history+b.N) * 1024, Retention: time.Hour,
	})
	require.NoError(b, err)
	b.Cleanup(func() { require.NoError(b, registry.Close()) })
	paths := make([]toolscontract.GraphPath, history)
	for i := range paths {
		paths[i] = benchmarkPathAt(i + 1)
	}
	published, err := registry.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: paths})
	require.NoError(b, err)
	request := toolscontract.ResultReferenceRequest{Snapshot: "view", Paths: make([]toolscontract.GraphPath, batch)}
	copy(request.Paths, paths[history-batch+1:])
	known := published.Paths[history-batch+1].Reference
	last := published.Paths[history-1].Reference
	latencies := make([]time.Duration, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		request.Paths[batch-1] = benchmarkPathAt(history + i + 1)
		started := time.Now()
		got, err := registry.PublishResultRefs(ctx, request)
		latencies[i] = time.Since(started)
		if err != nil || len(got.Paths) != batch || got.Paths[0].Reference != known || got.Paths[batch-1].Reference.Value == "" || got.Paths[batch-1].Reference == last {
			b.Fatalf("mixed publication returned %d records: %v", len(got.Paths), err)
		}
		last = got.Paths[batch-1].Reference
	}
	b.StopTimer()
	reportReferenceBenchmarkLatency(b, latencies)
}

// reportReferenceBenchmarkLatency emits nearest-rank percentiles of latency for this run.
func reportReferenceBenchmarkLatency(b *testing.B, latencies []time.Duration) {
	slices.Sort(latencies)
	b.ReportMetric(float64(latencies[(len(latencies)+1)/2-1].Nanoseconds()), "p50-ns/op")
	b.ReportMetric(float64(latencies[(len(latencies)*95+99)/100-1].Nanoseconds()), "p95-ns/op")
}

// benchmarkPathAt makes a distinct complete path by varying only its call site.
func benchmarkPathAt(line int) toolscontract.GraphPath {
	return toolscontract.GraphPath{NodeIDs: []string{"source", "sink"}, Edges: []toolscontract.EdgeInfo{
		{From: "source", To: "sink", Kind: basetypes.EdgeCalls, SourceFile: "app.go", Line: line, SourceCol: 1},
	}}
}

func checkReferenceBatch(registry *Registry, ctx context.Context, scope toolscontract.ReferenceScope, lookups []toolscontract.ReferenceLookup) error {
	bindings, err := registry.ResolveRefs(ctx, scope, lookups)
	if err != nil {
		return err
	}
	if len(bindings) != len(lookups) {
		return ErrUnavailable
	}
	for i, binding := range bindings {
		if binding.Err != nil || binding.Reference != lookups[i].Reference || binding.CanonicalID == "" {
			return ErrUnavailable
		}
	}
	return nil
}
