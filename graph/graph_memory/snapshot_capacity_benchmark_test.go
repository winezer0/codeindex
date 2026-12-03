package graph_memory

import (
	"context"
	"fmt"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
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
			indexRefs := secondaryFactReferences(graph)
			b.ResetTimer()
			for range b.N {
				snapshot, err := graph.cloneIndexedReadSnapshot(ctx)
				if err != nil {
					b.Fatal(err)
				}
				runtime.KeepAlive(snapshot)
			}
			b.ReportMetric(float64(fixture.nodes), "nodes/op")
			b.ReportMetric(float64(fixture.edges), "edges/op")
			b.ReportMetric(float64(indexRefs), "index_refs/op")
		})
	}
}

// secondaryFactReferences counts embedded node and edge references beyond the primary facts.
func secondaryFactReferences(graph *Graph) int {
	count := 0
	for _, shard := range graph.shards {
		count += len(shard.byQual)
		for _, index := range []map[string][]*basetypes.Node{shard.byFile, shard.byName, shard.byRepo} {
			for _, bucket := range index {
				count += len(bucket)
			}
		}
		for _, bucket := range shard.inEdges {
			count += len(bucket)
		}
	}
	return count
}

// BenchmarkFactSessionCapacity measures the detached facts with and without post-capture validation.
func BenchmarkFactSessionCapacity(b *testing.B) {
	for _, fixture := range []struct {
		name         string
		nodes, edges int
	}{{"spread", 4096, 8192}, {"node-heavy", 8192, 64}, {"edge-dense", 64, 8192}} {
		b.Run(fixture.name, func(b *testing.B) {
			graph := persistedDedupCloneGraph(b, fixture.name, fixture.nodes, fixture.edges)
			ctx := context.Background()
			b.Run("session", func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					err := graph.WithContextFactSession(ctx, func(reader graph_store.ContextFactReader) error {
						runtime.KeepAlive(reader)
						return nil
					})
					if err != nil {
						b.Fatal(err)
					}
				}
				b.ReportMetric(float64(fixture.nodes), "nodes/op")
				b.ReportMetric(float64(fixture.edges), "edges/op")
				b.ReportMetric(0, "index_refs/op")
			})
			b.Run("capture", func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					nodes, edges, err := graph.captureFacts(ctx, &Graph{})
					if err != nil {
						b.Fatal(err)
					}
					runtime.KeepAlive(nodes)
					runtime.KeepAlive(edges)
				}
			})
		})
	}
}

// TestFactSnapshotIsolation verifies detached facts, concurrent publication, and failure handling.
func TestFactSnapshotIsolation(t *testing.T) {
	ctx := t.Context()
	g := New()
	const repo = "facts"
	scopeID := registerMemoryTestScope(t, g, repo)
	codeScope, err := g.requireRegisteredScope(scopeID)
	require.NoError(t, err)
	source := canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Source", FilePath: "main.go", ScopeID: scopeID,
		Meta: map[string]any{"nested": []string{"original"}},
	}, repo))
	target := canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Target", FilePath: "pkg.go", ScopeID: scopeID,
	}, repo))
	edge := &basetypes.Edge{From: source.ID, To: target.ID, Kind: basetypes.EdgeCalls,
		Meta: map[string]any{"nested": []string{"original"}}}
	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{source, target}, []*basetypes.Edge{edge}))
	binding := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo,
		FilePath: "main.go", ImportPath: "example/pkg", LocalName: "pkg", ImportedName: "pkg",
		CandidateUnitIDs: []string{"unit-a", "unit-b"}, ResolutionState: basetypes.ResolutionAmbiguous}
	require.NoError(t, g.ReplaceImportBindingsInScopeContext(ctx, codeScope, binding.FilePath, completeTestImportBindings([]graph_store.ImportBinding{binding})))

	require.NoError(t, g.WithContextFactSession(ctx, func(reader graph_store.ContextFactReader) error {
		nodes, err := reader.NodesByKindContext(ctx, basetypes.KindFunction)
		require.NoError(t, err)
		require.ElementsMatch(t, []*basetypes.Node{source, target}, nodes)
		edges, err := reader.AllEdgesContext(ctx)
		require.NoError(t, err)
		require.Equal(t, []*basetypes.Edge{edge}, edges)
		bindings, err := reader.(graph_store.ScopedImportBindingSnapshotReader).ListAllImportBindingsInScopeContext(ctx, codeScope)
		require.NoError(t, err)
		require.Equal(t, []string{"unit-a", "unit-b"}, bindings[0].CandidateUnitIDs)
		bindings[0].CandidateUnitIDs[0] = "changed"
		original, err := g.ListAllImportBindingsInScopeContext(ctx, codeScope)
		require.NoError(t, err)
		require.Equal(t, []string{"unit-a", "unit-b"}, original[0].CandidateUnitIDs)
		edges[0].Meta["nested"].([]string)[0] = "changed"
		require.Equal(t, []string{"original"}, edge.Meta["nested"])
		require.NoError(t, g.ReplaceFromContext(ctx, New()))
		after, err := reader.AllEdgesContext(ctx)
		require.NoError(t, err)
		require.Equal(t, []string{"changed"}, after[0].Meta["nested"])
		return nil
	}))

	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{source, target}, []*basetypes.Edge{edge}))
	delete(g.shardFor(target.ID).nodes, target.ID)
	unexpected := func(graph_store.ContextFactReader) error {
		t.Error("callback ran for an invalid or canceled snapshot")
		return nil
	}
	require.ErrorIs(t, g.WithContextFactSession(ctx, unexpected), graph_store.ErrPersistedEdgeEndpoint)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, g.WithContextFactSession(canceled, unexpected), context.Canceled)
}

// TestFactSnapshotConcurrentBatch verifies that a fact snapshot cannot split an atomic write.
func TestFactSnapshotConcurrentBatch(t *testing.T) {
	ctx := t.Context()
	g := New()
	write := func(name string) error {
		return g.AddBatchContext(ctx, []*basetypes.Node{
			{ID: "left", Name: name, Kind: basetypes.KindFunction},
			{ID: "right", Name: name, Kind: basetypes.KindFunction},
		}, nil)
	}
	require.NoError(t, write("initial"))
	done := make(chan error, 1)
	go func() {
		for i := range 100 {
			if err := write(fmt.Sprint(i)); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for range 100 {
		require.NoError(t, g.WithContextFactSession(ctx, func(reader graph_store.ContextFactReader) error {
			nodes, err := reader.AllNodesContext(ctx)
			require.NoError(t, err)
			require.Len(t, nodes, 2)
			require.Equal(t, nodes[0].Name, nodes[1].Name)
			return nil
		}))
	}
	require.NoError(t, <-done)
}
