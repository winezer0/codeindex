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

func TestUnresolvedCallSnapshotRetainsValidationAndIsolation(t *testing.T) {
	ctx := t.Context()
	g := New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction}
	target := &basetypes.Node{ID: "target", Kind: basetypes.KindFunction}
	to := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Unknown", Language: basetypes.LanguageGo}).InitToNodeID()
	call := &basetypes.Edge{From: caller.ID, To: to, Kind: basetypes.EdgeCalls, Meta: map[string]any{"nested": []string{"live"}}}
	other := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeReferences}
	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{caller, target}, []*basetypes.Edge{call, other}))
	snapshot, err := g.SnapshotUnresolvedCallsContext(ctx)
	require.NoError(t, err)
	require.Len(t, snapshot, 1)
	require.Equal(t, to, snapshot[0].To)
	snapshot[0].Meta["nested"].([]string)[0] = "detached"
	live, err := g.GetOutEdgesContext(ctx, caller.ID)
	require.NoError(t, err)
	for _, e := range live {
		if e.Kind == basetypes.EdgeCalls {
			require.Equal(t, []string{"live"}, e.Meta["nested"])
		}
	}
	// Corrupt an unrelated record in an isolated fixture. Narrow capture
	// must still reject a read graph whose provenance would fail the old path.
	for _, e := range live {
		if e.Kind == basetypes.EdgeReferences {
			e.Origin = ""
		}
	}
	invalid, err := g.SnapshotUnresolvedCallsContext(ctx)
	require.ErrorIs(t, err, graph_store.ErrEdgeOriginMissing)
	require.Nil(t, invalid)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = g.SnapshotUnresolvedCallsContext(canceled)
	require.ErrorIs(t, err, context.Canceled)
}

func BenchmarkCrossRepoInputSnapshot(b *testing.B) {
	g := New()
	ctx := b.Context()
	nodes := make([]*basetypes.Node, 4096)
	for i := range nodes {
		nodes[i] = &basetypes.Node{ID: fmt.Sprintf("node-%d", i), Kind: basetypes.KindFunction, Meta: map[string]any{"attrs": []string{"caller", "scope", "evidence"}}}
	}
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Unknown", Language: basetypes.LanguageGo}).InitToNodeID()
	edges := make([]*basetypes.Edge, 8192)
	for i := range edges {
		from := nodes[(i/2)%len(nodes)].ID
		to := nodes[(i+1)%len(nodes)].ID
		kind := basetypes.EdgeReferences
		if i%64 == 0 {
			to = unresolved
			kind = basetypes.EdgeCalls
		}
		edges[i] = &basetypes.Edge{From: from, To: to, Kind: kind, Line: i + 1, Meta: map[string]any{"attrs": []string{"caller", "scope", "evidence"}}}
	}
	require.NoError(b, g.AddBatchContext(ctx, nodes, edges))
	b.Run("full", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			err := g.WithContextReadSession(ctx, func(r graph_store.ContextReader) error {
				edges, err := graph_store.ReadAllEdgesStrict(ctx, r)
				runtime.KeepAlive(edges)
				return err
			})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("unresolved-calls", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			edges, err := g.SnapshotUnresolvedCallsContext(ctx)
			if err != nil {
				b.Fatal(err)
			}
			if len(edges) != 128 {
				b.Fatalf("got %d calls, want 128", len(edges))
			}
			runtime.KeepAlive(edges)
		}
	})
}

// TestUnresolvedCallSnapshotChecksNonCallScopedEndpoints keeps the prior
// complete-graph endpoint gate even when the invalid edge won't be returned.
func TestUnresolvedCallSnapshotChecksNonCallScopedEndpoints(t *testing.T) {
	ctx := t.Context()
	g := New()
	const repo = "crossrepo-snapshot"
	scopeID := registerMemoryTestScope(t, g, repo)
	from := canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Caller", FilePath: "caller.go", ScopeID: scopeID,
	}, repo))
	target := canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Target", FilePath: "target.go", ScopeID: scopeID,
	}, repo))
	e := &basetypes.Edge{From: from.ID, To: target.ID, Kind: basetypes.EdgeReferences}
	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{from, target}, []*basetypes.Edge{e}))
	result, err := g.SnapshotUnresolvedCallsContext(ctx)
	require.NoError(t, err)
	require.Empty(t, result)
	delete(g.shardFor(target.ID).nodes, target.ID)
	result, err = g.SnapshotUnresolvedCallsContext(ctx)
	require.ErrorIs(t, err, graph_store.ErrPersistedEdgeEndpoint)
	require.Nil(t, result)
}
