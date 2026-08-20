package graph_memory

import (
	"context"
	"fmt"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestAddNode_Idempotent verifies the idempotency invariant for adding nodes to the graph:
// N repeated AddNode calls converge to the same Stats() and the same secondary index
// content as a single call. Without this guarantee, a daemon restart that re-runs
// IndexCtx on top of a loaded snapshot (without first evicting) would produce N times
// the byFile / byName / byRepo slice entries — the B1 symptom.
func TestAddNode_Idempotent(t *testing.T) {
	g := New()
	n := &basetypes.Node{
		ID:         "repo/a.go::Foo",
		Name:       "Foo",
		Kind:       basetypes.KindFunction,
		FilePath:   "repo/a.go",
		QualName:   "pkg.Foo",
		RepoPrefix: "repo",
	}

	g.AddNodeContext(context.Background(), n)
	base := graph_testutil.Stats(t, context.Background(), g)
	require.Equal(t, 1, base.TotalNodes)

	for i := 0; i < 10; i++ {
		g.AddNodeContext(context.Background(), n)
	}

	got := graph_testutil.Stats(t, context.Background(), g)
	assert.Equal(t, base.TotalNodes, got.TotalNodes,
		"duplicate AddNode must not grow node count")

	byFile := graph_testutil.FileNodes(t, context.Background(), g, "repo/a.go")
	assert.Len(t, byFile, 1, "byFile must not duplicate")
	byName := graph_testutil.NodesByName(t, context.Background(), g, "Foo")
	assert.Len(t, byName, 1, "byName must not duplicate")
	byRepo := graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repo")
	assert.Len(t, byRepo, 1, "byRepo must not duplicate")
	assert.Equal(t, n, graph_testutil.NodeByQualName(t, context.Background(), g, "pkg.Foo"))
}

// TestAddEdge_Idempotent is the edge counterpart of the node test. Under identical
// (From, To, Kind, FilePath, Line), repeated AddEdge calls converge to a single
// adjacency list entry. This is what makes the "edge count doubles on every daemon
// restart" symptom go away.
func TestAddEdge_Idempotent(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "b::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "b"})

	e := &basetypes.Edge{From: "b::B", To: "a::A", Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 7}
	for i := 0; i < 10; i++ {
		g.AddEdgeContext(context.Background(), e)
	}

	assert.Equal(t, 1, graph_testutil.EdgeCount(t, context.Background(), g), "duplicate AddEdge must not grow edge count")
	assert.Len(t, graph_testutil.OutEdges(t, context.Background(), g, "b::B"), 1, "outEdges must have exactly one entry")
	assert.Len(t, graph_testutil.InEdges(t, context.Background(), g, "a::A"), 1, "inEdges must have exactly one entry")
}

// TestAddEdge_DifferentFromSameTo protects the edgeKey shape: two edges with different
// From but identical (To, Kind, FilePath, Line) must both be preserved as distinct
// entries in the target's inEdges bucket. An early version of the sidecar omitted
// From from the key, causing two such edges to collide at the inEdges[to] index —
// the second AddEdge overwrote the first, and downstream BFS traversal lost one
// caller. Cross-repo impact was only restored once From was added to the key.
func TestAddEdge_DifferentFromSameTo(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "target::T", Name: "T", Kind: basetypes.KindFunction, FilePath: "t"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "caller1::C1", Name: "C1", Kind: basetypes.KindFunction, FilePath: "c1"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "caller2::C2", Name: "C2", Kind: basetypes.KindFunction, FilePath: "c2"})

	// Both edges lack FilePath/Line — a common shape in tests that
	// construct synthetic graphs. Without From in the key they would
	// dedup to one inEdges entry.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller1::C1", To: "target::T", Kind: basetypes.EdgeCalls})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller2::C2", To: "target::T", Kind: basetypes.EdgeCalls})

	in := graph_testutil.InEdges(t, context.Background(), g, "target::T")
	assert.Len(t, in, 2, "two distinct callers must both appear in inEdges")
}

// TestAddEdge_LineDisambiguates proves that two call sites from the same caller to the
// same callee but on different lines are both preserved — they are distinct edges,
// not duplicates. `foo(); foo();` inside one function must survive dedup.
func TestAddEdge_LineDisambiguates(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "b::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "b"})

	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "b::B", To: "a::A", Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 7})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "b::B", To: "a::A", Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 11})

	assert.Equal(t, 2, graph_testutil.EdgeCount(t, context.Background(), g), "different lines must produce distinct edges")
}

// TestAddNode_Replace verifies that re-adding a node with updated Meta preserves the
// slice position and replaces the pointer in place. This is the "same ID, new
// signature / new lines" case that happens during incremental reindexing after a
// file edit.
func TestAddNode_Replace(t *testing.T) {
	g := New()
	n1 := &basetypes.Node{ID: "a::X", Name: "X", Kind: basetypes.KindFunction, FilePath: "a",
		Meta: map[string]any{basetypes.MetaSignature: "X()"}}
	g.AddNodeContext(context.Background(), n1)

	n2 := &basetypes.Node{ID: "a::X", Name: "X", Kind: basetypes.KindFunction, FilePath: "a",
		Meta: map[string]any{basetypes.MetaSignature: "X(arg int)"}}
	g.AddNodeContext(context.Background(), n2)

	got := graph_testutil.Node(t, context.Background(), g, "a::X")
	require.NotNil(t, got)
	assert.Equal(t, "X(arg int)", got.Meta[basetypes.MetaSignature],
		"replacement must install new pointer")
	assert.Len(t, graph_testutil.FileNodes(t, context.Background(), g, "a"), 1, "byFile must not grow on replace")
	assert.Len(t, graph_testutil.NodesByName(t, context.Background(), g, "X"), 1, "byName must not grow on replace")
	// The slice entry must be the new pointer — readers iterate byFile
	// and rely on it reflecting the current node state.
	assert.Same(t, n2, graph_testutil.FileNodes(t, context.Background(), g, "a")[0])
}

// TestAddNode_MigrateBuckets verifies that when a replacement changes a node's
// FilePath / Name / PkgName, secondary index entries are migrated from the old
// bucket to the new one. Without this, a rename (uncommon but legitimate) would
// leave ghost entries in both buckets.
func TestAddNode_MigrateBuckets(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "x::X", Name: "OldName", Kind: basetypes.KindFunction,
		FilePath: "old.go", RepoPrefix: "oldrepo", QualName: "pkg.Old"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "x::X", Name: "NewName", Kind: basetypes.KindFunction,
		FilePath: "new.go", RepoPrefix: "newrepo", QualName: "pkg.New"})

	assert.Empty(t, graph_testutil.FileNodes(t, context.Background(), g, "old.go"), "old bucket must be emptied")
	assert.Len(t, graph_testutil.FileNodes(t, context.Background(), g, "new.go"), 1, "new bucket must have the entry")
	assert.Empty(t, graph_testutil.NodesByName(t, context.Background(), g, "OldName"))
	assert.Len(t, graph_testutil.NodesByName(t, context.Background(), g, "NewName"), 1)
	assert.Empty(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "oldrepo"))
	assert.Len(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "newrepo"), 1)
	assert.Nil(t, graph_testutil.NodeByQualName(t, context.Background(), g, "pkg.Old"))
	assert.NotNil(t, graph_testutil.NodeByQualName(t, context.Background(), g, "pkg.New"))
}

// TestAddNode_PreservesPkgNameOnEmptyDowngrade pins the warmup bug where some paths
// re-Added an existing repo-tagged node with PkgName="" — silently clearing it from
// byRepo[prefix] without touching the underlying nodes map. The user-visible symptom:
// per-repo queries (RepoStats / structured node filtering / RepoMemoryEstimate) for a repo whose
// nodes still existed in the graph returned empty. Defensive fix: a non-empty previous
// PkgName is sticky — an empty new value is promoted to the previous value instead of
// being allowed to silently peel the node out of its bucket.
func TestAddNode_PreservesPkgNameOnEmptyDowngrade(t *testing.T) {
	g := New()
	original := &basetypes.Node{
		ID: "myrepo/file.go::Foo", Name: "Foo", Kind: basetypes.KindFunction,
		FilePath: "myrepo/file.go", RepoPrefix: "myrepo",
	}
	g.AddNodeContext(context.Background(), original)
	require.Len(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "myrepo"), 1, "node must land in repository-filtered query at first add")

	// Re-add with empty PkgName (the buggy caller).
	g.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "myrepo/file.go::Foo", Name: "Foo", Kind: basetypes.KindFunction,
		FilePath: "myrepo/file.go",
		// PkgName intentionally empty.
	})

	assert.Len(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "myrepo"), 1,
		"byRepo[myrepo] must still contain the node after empty-prefix re-add")
	assert.NotNil(t, graph_testutil.Node(t, context.Background(), g, "myrepo/file.go::Foo"),
		"node itself must still exist")
	assert.Equal(t, "myrepo", graph_testutil.Node(t, context.Background(), g, "myrepo/file.go::Foo").RepoPrefix,
		"RepoPrefix on the stored node must be preserved")
}

// TestEvictFile_SwapWithLast exercises the sidecar-based swap-with-last removal path.
// Each file uses enough nodes that iteration order would expose a buggy sidecar
// position. The assertion is simple: after eviction, the graph has zero entries for
// the file.
func TestEvictFile_SwapWithLast(t *testing.T) {
	g := New()
	for i := 0; i < 100; i++ {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:       fmt.Sprintf("f.go::Sym%d", i),
			Name:     fmt.Sprintf("Sym%d", i),
			Kind:     basetypes.KindFunction,
			FilePath: "f.go",
		})
	}
	assert.Len(t, graph_testutil.FileNodes(t, context.Background(), g, "f.go"), 100)

	n, _, _ := g.EvictFileContext(context.Background(), "f.go")
	assert.Equal(t, 100, n)
	assert.Empty(t, graph_testutil.FileNodes(t, context.Background(), g, "f.go"))
	assert.Equal(t, 0, graph_testutil.NodeCount(t, context.Background(), g))
}

// TestRestartStability simulates a daemon restart cycle: snapshot into a new graph
// (by replaying AddNode/AddEdge, which is what loadSnapshot does), and verify that
// Stats() matches the original. Repeat several times to catch any cross-restart
// state drift.
//
// Before the sidecar landed, Stats().TotalEdges doubled each cycle; afterwards,
// the invariant holds for arbitrary N.
func TestRestartStability(t *testing.T) {
	orig := buildRepresentativeGraph()
	want := graph_testutil.Stats(t, context.Background(), orig)

	for cycle := 0; cycle < 5; cycle++ {
		replay := New()
		for _, n := range graph_testutil.AllNodes(t, context.Background(), orig) {
			replay.AddNodeContext(context.Background(), n)
		}
		for _, e := range graph_testutil.AllEdges(t, context.Background(), orig) {
			replay.AddEdgeContext(context.Background(), e)
		}

		// Simulate a second "IndexCtx on top" pass — this is what
		// the old warmup did after loadSnapshot. Without idempotent
		// writes, this pass doubles every edge.
		for _, n := range graph_testutil.AllNodes(t, context.Background(), orig) {
			replay.AddNodeContext(context.Background(), n)
		}
		for _, e := range graph_testutil.AllEdges(t, context.Background(), orig) {
			replay.AddEdgeContext(context.Background(), e)
		}

		got := graph_testutil.Stats(t, context.Background(), replay)
		assert.Equal(t, want.TotalNodes, got.TotalNodes,
			"cycle %d: node count drifted", cycle)
		assert.Equal(t, want.TotalEdges, got.TotalEdges,
			"cycle %d: edge count drifted (B1 regression)", cycle)
	}
}

func buildRepresentativeGraph() *Graph {
	g := New()
	// Build a small call graph that stresses every secondary index:
	// multiple files, multiple names, multiple repos, calls + imports.
	files := []struct {
		path, repo string
	}{
		{"r1/a.go", "r1"},
		{"r1/b.go", "r1"},
		{"r2/c.go", "r2"},
	}
	for _, f := range files {
		for i := 0; i < 5; i++ {
			g.AddNodeContext(context.Background(), &basetypes.Node{
				ID:         fmt.Sprintf("%s::Fn%d", f.path, i),
				Name:       fmt.Sprintf("Fn%d", i),
				Kind:       basetypes.KindFunction,
				FilePath:   f.path,
				RepoPrefix: f.repo,
			})
		}
	}
	// Add a few call edges between files.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "r1/a.go::Fn0", To: "r1/b.go::Fn1", Kind: basetypes.EdgeCalls, SourceFile: "r1/a.go", Line: 10})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "r1/a.go::Fn0", To: "r2/c.go::Fn2", Kind: basetypes.EdgeCalls, SourceFile: "r1/a.go", Line: 12})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "r1/b.go::Fn3", To: "r2/c.go::Fn4", Kind: basetypes.EdgeCalls, SourceFile: "r1/b.go", Line: 5})
	return g
}

// TestReindexEdge_UpdatesSidecar verifies that when the resolver changes an edge's To
// field (UNRS::X → real::X), ReindexEdge migrates the inEdges bucket plus both
// sidecars. A bug here would manifest as GetInEdges returning zero entries after
// resolution, or a subsequent AddEdge refusing to dedup because the sidecar key had
// already changed.
func TestReindexEdge_UpdatesSidecar(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "b::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "b"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "UNRS::real", Name: "real", Kind: basetypes.KindFunction, FilePath: "u"})

	e := &basetypes.Edge{From: "a::A", To: "UNRS::real", Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 3}
	g.AddEdgeContext(context.Background(), e)

	require.Len(t, graph_testutil.InEdges(t, context.Background(), g, "UNRS::real"), 1)
	require.Len(t, graph_testutil.InEdges(t, context.Background(), g, "b::B"), 0)

	// Resolver-style mutation.
	oldKey := basetypes.EdgeKeyOf(e)
	e.To = "b::B"
	require.NoError(t, g.ReindexEdgeByKeyContext(context.Background(), oldKey, e))

	assert.Len(t, graph_testutil.InEdges(t, context.Background(), g, "UNRS::real"), 0,
		"old target bucket must be emptied")
	assert.Len(t, graph_testutil.InEdges(t, context.Background(), g, "b::B"), 1,
		"new target bucket must hold the edge")

	// Adding the same edge with its NEW identity must dedup via the
	// updated sidecar — if ReindexEdge forgot to rewrite the
	// outEdgeIdx key, this would append a duplicate.
	g.AddEdgeContext(context.Background(), e)
	assert.Equal(t, 1, graph_testutil.EdgeCount(t, context.Background(), g), "AddEdge after ReindexEdge must still dedup")
}

// TestRemoveEdgeFromBucket_SwappedEdgeWithMutatedTo regression-tests the daemon crash:
//
//	panic: runtime error: index out of range [N] with length N
//	  graph.addEdgeToBucket
//	  graph.(*Graph).ReindexEdge
//	  resolver.(*Resolver).ResolveAll
//
// The resolver's serial pass mutates `j.edge.To = j.newTo` before acquiring the shard
// lock. If the swap-with-last inside removeEdgeFromBucket lands on an edge whose .To
// was already mutated in the same batch (e.g. another task in the same bucket),
// recomputing keyOf(swapped) returns the NEW key, while the sidecar still has an entry
// under the ORIGINAL key pointing past the shrunk slice. The next AddEdge colliding
// with that orphaned key panics.
//
// The fix stores each entry's insertion-time edgeKey in a parallel slice
// (outEdgeKeys / inEdgeKeys) so sidecar updates are independent of the live Edge struct.
func TestRemoveEdgeFromBucket_SwappedEdgeWithMutatedTo(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "b::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "b"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "x::X", Name: "X", Kind: basetypes.KindFunction, FilePath: "x"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "y::Y", Name: "Y", Kind: basetypes.KindFunction, FilePath: "y"})

	// Two edges share an unresolved bucket. We'll mutate eSwapped's To
	// out-of-band (mimicking the resolver's pre-lock mutation) before
	// removing eHead, forcing eSwapped to be the swap-with-last
	// element. With the bug, the sidecar update used keyOf(eSwapped)
	// — a different key than the one eSwapped was indexed under —
	// leaving a stale entry that pointed past the shrunk slice.
	const target = "UNRS::shared"
	eHead := &basetypes.Edge{From: "a::A", To: target, Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 1}
	eSwapped := &basetypes.Edge{From: "b::B", To: target, Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 2}
	g.AddEdgeContext(context.Background(), eHead)
	g.AddEdgeContext(context.Background(), eSwapped)
	require.Len(t, graph_testutil.InEdges(t, context.Background(), g, target), 2)

	// Out-of-band mutation: eSwapped.To changes BUT we don't yet
	// ReindexEdge. This models the in-flight window in
	// resolver.go's serial pass.
	eSwapped.To = "x::X"

	// Now remove eHead via ReindexEdge — this triggers the swap that
	// previously corrupted the sidecar.
	oldHead := basetypes.EdgeKeyOf(eHead)
	eHead.To = "y::Y"
	require.NoError(t, g.ReindexEdgeByKeyContext(context.Background(), oldHead, eHead))

	// With the bug, inEdgeIdx[target] still held an orphan entry under
	// eSwapped's ORIGINAL key (To=target) at position 1 — past the
	// now-shrunk slice (length 1, valid index only 0). Any subsequent
	// AddEdge whose key collides with that stale entry would do
	// `bucket[target][1] = newEdge` and panic with
	// "index out of range [1] with length 1".
	//
	// Construct exactly that collision: a fresh edge sharing
	// eSwapped's original (From, To, Kind, FilePath, Line) tuple,
	// which is what the resolver does when it pre-stages a duplicate
	// pending edge from another file at the same line.
	collision := &basetypes.Edge{From: "b::B", To: target, Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 2}
	require.NotPanics(t, func() {
		g.AddEdgeContext(context.Background(), collision)
	}, "addEdgeToBucket must not panic on a stale sidecar position")

	// eHead has been migrated to its new target.
	assert.Len(t, graph_testutil.InEdges(t, context.Background(), g, "y::Y"), 1, "eHead's new target should hold one edge")
}

// TestReindexEdge_OutEdgeKeysStayConsistent regression-tests the daemon warmup panic:
//
//	panic: runtime error: index out of range [61] with length 58
//	  graph.removeEdgeFromBucket
//	  graph.(*Graph).evictEdgesLocked
//	  graph.(*Graph).EvictFile
//	  indexer.(*Indexer).indexFile
//	  indexer.(*Indexer).IncrementalReindex
//
// Failure mode: ReindexEdge updates outEdgeIdx[oldKey→newKey] but does not update the
// parallel outEdgeKeys[pos] slice. A subsequent swap-with-last removal in the same
// outEdges bucket reads outEdgeKeys[swappedPos] — finds the stale insertion-time key —
// and re-inserts that key into outEdgeIdx pointing at the swapped slot. outEdgeIdx then
// holds both the live newKey (still pointing at the pre-swap position) and a stale key
// entry. The next operation targeting the original position finds the slice has shrunk
// past that position and panics.
//
// Fix: ReindexEdge rewrites outEdgeKeys[pos] = newKey alongside the outEdgeIdx update,
// so the parallel slice never holds a stale key.
func TestReindexEdge_OutEdgeKeysStayConsistent(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t1", Name: "t1", Kind: basetypes.KindFunction, FilePath: "t1"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t2", Name: "t2", Kind: basetypes.KindFunction, FilePath: "t2"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t3", Name: "t3", Kind: basetypes.KindFunction, FilePath: "t3"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t2-prime", Name: "t2'", Kind: basetypes.KindFunction, FilePath: "t2p"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t2-prime-prime", Name: "t2''", Kind: basetypes.KindFunction, FilePath: "t2pp"})

	// Three edges share the same From, populating one outEdges bucket
	// with three slots. Distinct lines so the keys differ.
	e1 := &basetypes.Edge{From: "a::A", To: "t1", Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 1}
	e2 := &basetypes.Edge{From: "a::A", To: "t2", Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 2}
	e3 := &basetypes.Edge{From: "a::A", To: "t3", Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 3}
	g.AddEdgeContext(context.Background(), e1)
	g.AddEdgeContext(context.Background(), e2)
	g.AddEdgeContext(context.Background(), e3)
	require.Len(t, graph_testutil.OutEdges(t, context.Background(), g, "a::A"), 3)

	// ReindexEdge e2 — outEdgeKeys[1] would stay stale before the fix.
	oldKey := basetypes.EdgeKeyOf(e2)
	e2.To = "t2-prime"
	require.NoError(t, g.ReindexEdgeByKeyContext(context.Background(), oldKey, e2))

	// Force a swap-with-last in the outEdges["a::A"] bucket by
	// removing e1. With the bug, this propagates the stale key for
	// slot 1 (e2's original key) into outEdgeIdx.
	removed, err := g.RemoveEdgeContext(context.Background(), e1.From, e1.To, e1.Kind)
	require.NoError(t, err)
	require.True(t, removed)

	// ReindexEdge e2 a second time — drives outEdgeIdx into the
	// inconsistent state where it holds both the new key and the
	// stale key from the previous swap.
	oldKey = basetypes.EdgeKeyOf(e2)
	e2.To = "t2-prime-prime"
	require.NoError(t, g.ReindexEdgeByKeyContext(context.Background(), oldKey, e2))

	// Removal that touches the bucket must NOT panic. With the bug,
	// removing e3 via its resolved key triggered
	// `slice[pos] = slice[last]` with pos past the shrunk slice.
	require.NotPanics(t, func() {
		g.RemoveEdgeContext(context.Background(), e3.From, e3.To, e3.Kind)
	}, "swap-with-last after repeated ReindexEdge must not panic")

	// e2 still queryable at its final target — sanity check that the
	// bucket bookkeeping survived intact.
	out := graph_testutil.OutEdges(t, context.Background(), g, "a::A")
	require.Len(t, out, 1)
	assert.Equal(t, "t2-prime-prime", out[0].To)
}

// TestEvictFile_AfterReindex regression-tests the same panic through the eviction path
// the daemon actually hits (EvictFile → evictEdgesLocked), not through the public
// RemoveEdge API. The test sets up the exact corruption window from the daemon panic:
//
//  1. A multi-edge outEdges bucket on a single From.
//  2. A ReindexEdge targeting a non-last slot in that bucket — whose outEdgeKeys
//     goes stale (still holds the pre-mutation key).
//  3. A swap-with-last removal at the front of the bucket pulls the stale key into
//     outEdgeIdx pointing at the swapped position.
//  4. The slice then shrinks past that position.
//  5. An EvictFile on the reindexed edge's new target, iterating inEdges[that target],
//     picks up the still-correct live key from inEdgeKeys, and calls
//     removeEdgeFromBucket(outEdges, ...) on the From bucket. With the bug, outEdgeIdx
//     still holds a live key pointing past the shrunk slice → panic.
func TestEvictFile_AfterReindex(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "src/a.go::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "src/a.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t1.go::T1", Name: "T1", Kind: basetypes.KindFunction, FilePath: "t1.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t2.go::T2", Name: "T2", Kind: basetypes.KindFunction, FilePath: "t2.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t3.go::T3", Name: "T3", Kind: basetypes.KindFunction, FilePath: "t3.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "t2p.go::T2P", Name: "T2P", Kind: basetypes.KindFunction, FilePath: "t2p.go"})

	// Three outgoing edges from A — slot 1 is the one we'll reindex.
	e1 := &basetypes.Edge{From: "src/a.go::A", To: "t1.go::T1", Kind: basetypes.EdgeCalls, SourceFile: "src/a.go", Line: 1}
	e2 := &basetypes.Edge{From: "src/a.go::A", To: "t2.go::T2", Kind: basetypes.EdgeCalls, SourceFile: "src/a.go", Line: 2}
	e3 := &basetypes.Edge{From: "src/a.go::A", To: "t3.go::T3", Kind: basetypes.EdgeCalls, SourceFile: "src/a.go", Line: 3}
	g.AddEdgeContext(context.Background(), e1)
	g.AddEdgeContext(context.Background(), e2)
	g.AddEdgeContext(context.Background(), e3)

	// Step 1: reindex e2's To. Without the fix, outEdgeKeys[1] keeps
	// the pre-mutation key while outEdgeIdx swaps to the new key.
	oldKey := basetypes.EdgeKeyOf(e2)
	e2.To = "t2p.go::T2P"
	require.NoError(t, g.ReindexEdgeByKeyContext(context.Background(), oldKey, e2))

	// Step 2: evict T1 — its inEdges bucket holds e1; Phase 2 of
	// evictEdgesLocked calls removeEdgeFromBucket(outEdges["src/a.go::A"], k_for_e1).
	// Inside, swap-with-last picks slot 2's key (k_for_e3 — correct)
	// because slot 2 is what the swap consumes. So no panic yet, but
	// after the swap the bucket is shape [e3, e2] with outEdgeKeys
	// = [k_for_e3, STALE_pre-reindex_e2_key].
	require.NotPanics(t, func() { g.EvictFileContext(context.Background(), "t1.go") })

	// Step 3: evict T3 — its inEdges bucket now points at the
	// swapped slot 0 (e3). removeEdgeFromBucket(outEdges, k_for_e3)
	// runs, swap-with-last picks up outEdgeKeys[1] which is the
	// STALE key. With the bug, that stale key gets re-inserted into
	// outEdgeIdx at position 0 alongside the still-live e2 key
	// (which now points at position 1, but the slice has shrunk to
	// length 1).
	require.NotPanics(t, func() { g.EvictFileContext(context.Background(), "t3.go") })

	// Step 4: evict T2P. inEdges[T2P] holds e2 with inEdgeKeys
	// carrying the LIVE key (insertion via addEdgeToBucket during
	// ReindexEdge used the new key). removeEdgeFromBucket(outEdges
	// ["src/a.go::A"], LIVE_key) looks up outEdgeIdx[LIVE_key] = 1,
	// then tries slice[1] in a slice of length 1 → panic with the
	// bug, clean removal with the fix.
	require.NotPanics(t, func() {
		g.EvictFileContext(context.Background(), "t2p.go")
	}, "EvictFile on the reindexed edge's new target must not panic on stale outEdgeIdx")

	// All edges removed — bucket should be empty.
	assert.Empty(t, graph_testutil.OutEdges(t, context.Background(), g, "src/a.go::A"), "outEdges bucket must drain after every target was evicted")
}

// edgeIdentityGraph builds a two-node graph with one A→B calls edge at
// the given Origin, returning the graph and the live in-graph edge.
func edgeIdentityGraph(t *testing.T, origin string) (*Graph, *basetypes.Edge) {
	t.Helper()
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "p/a.go::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "p/a.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "p/b.go::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "p/b.go"})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: origin})
	out := graph_testutil.OutEdges(t, context.Background(), g, "p/a.go::A")
	require.Len(t, out, 1)
	return g, out[0]
}

// TestSetEdgeProvenance_ChangesIdentityAndCounts proves SetEdgeProvenance is a
// delete-then-insert of edge identity: a real Origin change flips the IdentityHash
// and bumps the revision counter by exactly one, while the logical adjacency slot
// is unaffected.
func TestSetEdgeProvenance_ChangesIdentityAndCounts(t *testing.T) {
	g, e := edgeIdentityGraph(t, basetypes.OriginTextMatched)
	require.Equal(t, 0, g.EdgeIdentityRevisions(), "fresh graph has no provenance churn")

	before := e.IdentityHash()
	changed, _ := g.SetEdgeProvenanceContext(context.Background(), e, basetypes.OriginLSPResolved)

	assert.True(t, changed, "upgrading Origin must report an identity change")
	assert.Equal(t, basetypes.OriginLSPResolved, e.Origin, "Origin must be applied")
	assert.NotEqual(t, before, e.IdentityHash(), "identity hash must change with Origin")
	assert.Equal(t, 1, g.EdgeIdentityRevisions(), "exactly one revision recorded")

	// The logical edge is unchanged — same single adjacency entry.
	assert.Len(t, graph_testutil.OutEdges(t, context.Background(), g, "p/a.go::A"), 1, "outEdges count must not change")
	assert.Len(t, graph_testutil.InEdges(t, context.Background(), g, "p/b.go::B"), 1, "inEdges count must not change")
}

// TestSetEdgeProvenance_NoOpWhenOriginUnchanged proves SetEdgeProvenance is a no-op
// when the call does not actually change the Origin: identity is stable, the counter
// is unaffected, and the return value is false.
func TestSetEdgeProvenance_NoOpWhenOriginUnchanged(t *testing.T) {
	g, e := edgeIdentityGraph(t, basetypes.OriginASTResolved)
	before := e.IdentityHash()

	changed, _ := g.SetEdgeProvenanceContext(context.Background(), e, basetypes.OriginASTResolved)

	assert.False(t, changed, "setting Origin to its current value is a no-op")
	assert.Equal(t, before, e.IdentityHash(), "identity hash must be stable on a no-op")
	assert.Equal(t, 0, g.EdgeIdentityRevisions(), "a no-op must not bump the counter")
}

// TestSetEdgeProvenance_RederivesTierWhenSet confirms Tier — the only Origin-derived
// tag on an edge — is re-derived when already populated, and stays empty (the memory
// default) when not set.
func TestSetEdgeProvenance_RederivesTierWhenSet(t *testing.T) {
	g, e := edgeIdentityGraph(t, basetypes.OriginTextMatched)
	g.SetEdgeProvenanceContext(context.Background(), e, basetypes.OriginLSPResolved)
	assert.Equal(t, basetypes.TierLSP, e.ResolutionTier())
}

// TestAddEdge_ReaddWithUpgradedOriginCounts proves the second mutation path: re-adding
// an edge with the same logical key but an upgraded Origin (the resolver's AddEdge-based
// upgrade path) replaces the slot in place and counts as exactly one identity revision —
// without creating a parallel duplicate edge.
func TestAddEdge_ReaddWithUpgradedOriginCounts(t *testing.T) {
	g, _ := edgeIdentityGraph(t, basetypes.OriginTextMatched)
	require.Equal(t, 0, g.EdgeIdentityRevisions())

	// Re-add the same logical edge with a stronger Origin.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: basetypes.OriginLSPResolved})

	assert.Equal(t, 1, graph_testutil.EdgeCount(t, context.Background(), g), "re-add must not create a parallel edge")
	assert.Len(t, graph_testutil.OutEdges(t, context.Background(), g, "p/a.go::A"), 1, "still one outEdge")
	assert.Len(t, graph_testutil.InEdges(t, context.Background(), g, "p/b.go::B"), 1, "still one inEdge")
	assert.Equal(t, 1, g.EdgeIdentityRevisions(), "the Origin upgrade on re-add must be counted once")
	assert.Equal(t, basetypes.OriginLSPResolved, graph_testutil.OutEdges(t, context.Background(), g, "p/a.go::A")[0].Origin, "newer Origin wins")
}

// TestAddEdge_ReaddWithSameOriginDoesNotCount proves that an idempotent re-add carrying
// the same Origin is not mistaken for a provenance change.
func TestAddEdge_ReaddWithSameOriginDoesNotCount(t *testing.T) {
	g, _ := edgeIdentityGraph(t, basetypes.OriginASTResolved)
	for i := 0; i < 5; i++ {
		g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: basetypes.OriginASTResolved})
	}
	assert.Equal(t, 1, graph_testutil.EdgeCount(t, context.Background(), g), "idempotent re-add must not grow the edge count")
	assert.Equal(t, 0, g.EdgeIdentityRevisions(), "re-add with an unchanged Origin is not a revision")
}

// TestVerifyEdgeIdentities_PassesOnNormalGraph proves that a graph built only through
// sanctioned mutation paths (AddEdge, SetEdgeProvenance) is internally consistent —
// the out-edge and in-edge views agree on the identity of every edge that carries provenance.
func TestVerifyEdgeIdentities_PassesOnNormalGraph(t *testing.T) {
	g := New()
	for _, id := range []string{"p/a.go::A", "p/b.go::B", "p/c.go::C"} {
		g.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFunction, FilePath: id})
	}
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 3, Origin: basetypes.OriginTextMatched})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "p/a.go::A", To: "p/c.go::C", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 4, Origin: basetypes.OriginASTResolved})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "p/b.go::B", To: "p/c.go::C", Kind: basetypes.EdgeReferences, SourceFile: "p/b.go", Line: 9})

	require.NoError(t, g.VerifyEdgeIdentities(), "freshly built graph must be identity-consistent")

	// A sanctioned provenance change keeps the graph consistent.
	out := graph_testutil.OutEdges(t, context.Background(), g, "p/a.go::A")
	require.NotEmpty(t, out)
	g.SetEdgeProvenanceContext(context.Background(), out[0], basetypes.OriginLSPResolved)
	require.NoError(t, g.VerifyEdgeIdentities(), "SetEdgeProvenance must preserve identity consistency")
}

// TestVerifyEdgeIdentities_CatchesDivergentOrigin proves the verifier is not vacuous:
// when an edge's Origin is changed on only one adjacency view (the failure mode of
// cloning the edge object and mutating Origin without routing through SetEdgeProvenance),
// VerifyEdgeIdentities reports the inconsistency.
func TestVerifyEdgeIdentities_CatchesDivergentOrigin(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "p/a.go::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "p/a.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "p/b.go::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "p/b.go"})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: basetypes.OriginTextMatched})
	require.NoError(t, g.VerifyEdgeIdentities())

	// Simulate the bug: the in-edge bucket gets a *different* edge
	// object whose Origin diverges from the out-edge view. addEdgeToBucket
	// keys on the Origin-free logical key, so this overwrites the slot
	// with a copy rather than appending.
	sTo := g.shardFor("p/b.go::B")
	sTo.mu.Lock()
	divergent := &basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: basetypes.OriginLSPResolved}
	addEdgeToBucket(sTo.inEdges, sTo.inEdgeKeys, sTo.inEdgeIdx, "p/b.go::B", divergent)
	sTo.mu.Unlock()

	err := g.VerifyEdgeIdentities()
	require.Error(t, err, "a divergent-Origin edge across adjacency views must be caught")
	assert.Contains(t, err.Error(), "p/a.go::A", "the error must name the offending edge")
}
