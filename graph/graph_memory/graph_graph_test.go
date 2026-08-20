package graph_memory

import (
	"context"
	"sync"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func makeNode(id, name string, kind basetypes.NodeKind, file, lang string) *basetypes.Node {
	return &basetypes.Node{
		ID:        id,
		Kind:      kind,
		Name:      name,
		QualName:  "pkg." + name,
		FilePath:  file,
		StartLine: 1,
		EndLine:   10,
		Language:  lang,
	}
}

func TestAddAndGetNode(t *testing.T) {
	g := New()
	n := makeNode("a.go::Foo", "Foo", basetypes.KindFunction, "a.go", "go")
	g.AddNodeContext(context.Background(), n)

	assert.Equal(t, n, graph_testutil.Node(t, context.Background(), g, "a.go::Foo"))
	assert.Equal(t, n, graph_testutil.NodeByQualName(t, context.Background(), g, "pkg.Foo"))
	assert.Equal(t, []*basetypes.Node{n}, graph_testutil.NodesByName(t, context.Background(), g, "Foo"))
	assert.Equal(t, []*basetypes.Node{n}, graph_testutil.FileNodes(t, context.Background(), g, "a.go"))
	assert.Nil(t, graph_testutil.Node(t, context.Background(), g, "nonexistent"))
}

func TestAddAndGetEdge(t *testing.T) {
	g := New()
	n1 := makeNode("a.go::Foo", "Foo", basetypes.KindFunction, "a.go", "go")
	n2 := makeNode("b.go::Bar", "Bar", basetypes.KindFunction, "b.go", "go")
	g.AddNodeContext(context.Background(), n1)
	g.AddNodeContext(context.Background(), n2)

	e := &basetypes.Edge{From: n1.ID, To: n2.ID, Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 5}
	g.AddEdgeContext(context.Background(), e)

	out := graph_testutil.OutEdges(t, context.Background(), g, n1.ID)
	require.Len(t, out, 1)
	assert.Equal(t, basetypes.EdgeCalls, out[0].Kind)

	in := graph_testutil.InEdges(t, context.Background(), g, n2.ID)
	require.Len(t, in, 1)
	assert.Equal(t, n1.ID, in[0].From)
}

func TestEvictFile(t *testing.T) {
	g := New()
	n1 := makeNode("a.go::Foo", "Foo", basetypes.KindFunction, "a.go", "go")
	n2 := makeNode("a.go::Bar", "Bar", basetypes.KindFunction, "a.go", "go")
	n3 := makeNode("b.go::Baz", "Baz", basetypes.KindFunction, "b.go", "go")
	g.AddNodeContext(context.Background(), n1)
	g.AddNodeContext(context.Background(), n2)
	g.AddNodeContext(context.Background(), n3)

	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: n1.ID, To: n3.ID, Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 1})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: n3.ID, To: n2.ID, Kind: basetypes.EdgeCalls, SourceFile: "b.go", Line: 2})

	nodesRm, edgesRm, _ := g.EvictFileContext(context.Background(), "a.go")
	assert.Equal(t, 2, nodesRm)
	assert.Equal(t, 2, edgesRm) // both edges reference evicted node IDs

	assert.Nil(t, graph_testutil.Node(t, context.Background(), g, "a.go::Foo"))
	assert.Nil(t, graph_testutil.Node(t, context.Background(), g, "a.go::Bar"))
	assert.NotNil(t, graph_testutil.Node(t, context.Background(), g, "b.go::Baz"))

	// Edge from b.go to a.go::Bar should also be cleaned from inEdges.
	assert.Empty(t, graph_testutil.OutEdges(t, context.Background(), g, "a.go::Foo"))
}

func TestEvictFile_NoNodes(t *testing.T) {
	g := New()
	n, e, _ := g.EvictFileContext(context.Background(), "nonexistent.go")
	assert.Equal(t, 0, n)
	assert.Equal(t, 0, e)
}

func TestNodeAndEdgeCount(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), makeNode("a.go::A", "A", basetypes.KindFunction, "a.go", "go"))
	g.AddNodeContext(context.Background(), makeNode("b.go::B", "B", basetypes.KindType, "b.go", "go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a.go::A", To: "b.go::B", Kind: basetypes.EdgeReferences, SourceFile: "a.go", Line: 1})

	assert.Equal(t, 2, graph_testutil.NodeCount(t, context.Background(), g))
	assert.Equal(t, 1, graph_testutil.EdgeCount(t, context.Background(), g))
}

func TestStats(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), makeNode("a.go::A", "A", basetypes.KindFunction, "a.go", "go"))
	g.AddNodeContext(context.Background(), makeNode("b.go::B", "B", basetypes.KindType, "b.go", "go"))
	g.AddNodeContext(context.Background(), makeNode("c.ts::C", "C", basetypes.KindFunction, "c.ts", "typescript"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a.go::A", To: "b.go::B", Kind: basetypes.EdgeReferences, SourceFile: "a.go", Line: 1})

	s := graph_testutil.Stats(t, context.Background(), g)
	assert.Equal(t, 3, s.TotalNodes)
	assert.Equal(t, 1, s.TotalEdges)
	assert.Equal(t, 2, s.ByKind["function"])
	assert.Equal(t, 1, s.ByKind["type"])
	assert.Equal(t, 2, s.ByLanguage["go"])
	assert.Equal(t, 1, s.ByLanguage["typescript"])
}

func TestStatsIncludesNodesWithoutSourceLanguage(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), makeNode("contract", "GET /users", basetypes.KindContract, "routes.go", ""))

	s := graph_testutil.Stats(t, context.Background(), g)
	assert.Equal(t, 1, s.ByKind[string(basetypes.KindContract)])
	assert.Equal(t, 1, s.ByLanguage[""])
}

func TestAllNodesAndEdges(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), makeNode("a.go::A", "A", basetypes.KindFunction, "a.go", "go"))
	g.AddNodeContext(context.Background(), makeNode("b.go::B", "B", basetypes.KindFunction, "b.go", "go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a.go::A", To: "b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 1})

	assert.Len(t, graph_testutil.AllNodes(t, context.Background(), g), 2)
	assert.Len(t, graph_testutil.AllEdges(t, context.Background(), g), 1)
}

func TestConcurrency(t *testing.T) {
	g := New()
	var wg sync.WaitGroup

	// Concurrent writers.
	for i := range 50 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := "file.go::" + string(rune('A'+i))
			n := makeNode(id, string(rune('A'+i)), basetypes.KindFunction, "file.go", "go")
			n.QualName = "" // avoid collision
			g.AddNodeContext(context.Background(), n)
		}(i)
	}

	// Concurrent readers.
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = graph_testutil.NodeCount(t, context.Background(), g)
			_ = graph_testutil.FileNodes(t, context.Background(), g, "file.go")
			_ = graph_testutil.Stats(t, context.Background(), g)
		}()
	}

	wg.Wait()
}

func TestValidNodeKind(t *testing.T) {
	assert.True(t, basetypes.ValidNodeKind(basetypes.KindFunction))
	assert.True(t, basetypes.ValidNodeKind(basetypes.KindFile))
	assert.False(t, basetypes.ValidNodeKind("unknown"))
}

func makeRepoNode(id, name string, kind basetypes.NodeKind, file, lang, repo string) *basetypes.Node {
	return stampMemoryTestNode(&basetypes.Node{
		ID:        id,
		Kind:      kind,
		Name:      name,
		QualName:  repo + "." + name,
		FilePath:  file,
		StartLine: 1,
		EndLine:   10,
		Language:  lang,
	}, repo)
}

func TestAddNode_ByRepoIndex(t *testing.T) {
	g := New()
	n1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	n2 := makeRepoNode("repoB/b.go::Bar", "Bar", basetypes.KindFunction, "repoB/b.go", "go", "repoB")
	n3 := makeRepoNode("repoA/c.go::Baz", "Baz", basetypes.KindType, "repoA/c.go", "go", "repoA")
	g.AddNodeContext(context.Background(), n1)
	g.AddNodeContext(context.Background(), n2)
	g.AddNodeContext(context.Background(), n3)

	repoANodes := graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA")
	assert.Len(t, repoANodes, 2)
	repoBNodes := graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoB")
	assert.Len(t, repoBNodes, 1)
	assert.Equal(t, "Bar", repoBNodes[0].Name)
}

func TestAddNode_EmptyPkgName(t *testing.T) {
	g := New()
	n := makeNode("a.go::Foo", "Foo", basetypes.KindFunction, "a.go", "go")
	g.AddNodeContext(context.Background(), n)

	// Nodes without PkgName should not appear in byRepo.
	assert.Empty(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, ""))
	assert.Empty(t, graph_testutil.RepoPrefixValues(t, context.Background(), g))
}

func TestQueryNodesByRepoPrefix_ReturnsCopy(t *testing.T) {
	g := New()
	n := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	g.AddNodeContext(context.Background(), n)

	nodes := graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA")
	nodes[0] = nil // mutate the returned slice
	assert.NotNil(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA")[0], "query result should be a copy")
}

func TestQueryNodesByRepoPrefix_NotFound(t *testing.T) {
	g := New()
	assert.Empty(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "nonexistent"))
}

func TestEvictRepo(t *testing.T) {
	g := New()
	nA1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	nA2 := makeRepoNode("repoA/a.go::Bar", "Bar", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	nB1 := makeRepoNode("repoB/b.go::Baz", "Baz", basetypes.KindFunction, "repoB/b.go", "go", "repoB")
	g.AddNodeContext(context.Background(), nA1)
	g.AddNodeContext(context.Background(), nA2)
	g.AddNodeContext(context.Background(), nB1)

	// Edges: intra-repoA, cross-repo A→B, intra-repoB self-ref
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: nA1.ID, To: nA2.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 1})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: nA1.ID, To: nB1.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 2, CrossRepo: true})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: nB1.ID, To: nA2.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoB/b.go", Line: 3, CrossRepo: true})

	nodesRm, edgesRm, _ := g.EvictRepoContext(context.Background(), memoryTestRepositoryScope("repoA"))
	assert.Equal(t, 2, nodesRm)
	assert.Equal(t, 3, edgesRm) // all 3 edges reference repoA nodes

	// repoA nodes gone.
	assert.Nil(t, graph_testutil.Node(t, context.Background(), g, "repoA/a.go::Foo"))
	assert.Nil(t, graph_testutil.Node(t, context.Background(), g, "repoA/a.go::Bar"))
	assert.Empty(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA"))

	// repoB node still present.
	assert.NotNil(t, graph_testutil.Node(t, context.Background(), g, "repoB/b.go::Baz"))
	assert.Len(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoB"), 1)

	// byName cleaned for evicted nodes.
	assert.Empty(t, graph_testutil.NodesByName(t, context.Background(), g, "Foo"))
	assert.Empty(t, graph_testutil.NodesByName(t, context.Background(), g, "Bar"))
	assert.Len(t, graph_testutil.NodesByName(t, context.Background(), g, "Baz"), 1)

	// byFile cleaned for evicted nodes.
	assert.Empty(t, graph_testutil.FileNodes(t, context.Background(), g, "repoA/a.go"))
	assert.Len(t, graph_testutil.FileNodes(t, context.Background(), g, "repoB/b.go"), 1)
}

func TestEvictRepo_NoNodes(t *testing.T) {
	g := New()
	n, e, _ := g.EvictRepoContext(context.Background(), memoryTestRepositoryScope("nonexistent"))
	assert.Equal(t, 0, n)
	assert.Equal(t, 0, e)
}

func TestEvictRepo_QualNameCleaned(t *testing.T) {
	g := New()
	n := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	g.AddNodeContext(context.Background(), n)

	assert.NotNil(t, graph_testutil.NodeByQualName(t, context.Background(), g, "repoA.Foo"))
	g.EvictRepoContext(context.Background(), memoryTestRepositoryScope("repoA"))
	assert.Nil(t, graph_testutil.NodeByQualName(t, context.Background(), g, "repoA.Foo"))
}

func TestRepoStats(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA"))
	g.AddNodeContext(context.Background(), makeRepoNode("repoA/b.go::Bar", "Bar", basetypes.KindType, "repoA/b.go", "go", "repoA"))
	g.AddNodeContext(context.Background(), makeRepoNode("repoB/c.ts::Baz", "Baz", basetypes.KindFunction, "repoB/c.ts", "typescript", "repoB"))

	// Edge from repoA node.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "repoA/a.go::Foo", To: "repoA/b.go::Bar", Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 1})
	// Cross-repo edge from repoA to repoB.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "repoA/a.go::Foo", To: "repoB/c.ts::Baz", Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 2, CrossRepo: true})

	stats := graph_testutil.RepoStats(t, context.Background(), g)
	require.Len(t, stats, 2)

	sA := stats["repoA"]
	assert.Equal(t, 2, sA.TotalNodes)
	assert.Equal(t, 2, sA.TotalEdges) // both edges originate from repoA
	assert.Equal(t, 1, sA.ByKind["function"])
	assert.Equal(t, 1, sA.ByKind["type"])
	assert.Equal(t, 2, sA.ByLanguage["go"])

	sB := stats["repoB"]
	assert.Equal(t, 1, sB.TotalNodes)
	assert.Equal(t, 0, sB.TotalEdges) // no edges originate from repoB
	assert.Equal(t, 1, sB.ByKind["function"])
	assert.Equal(t, 1, sB.ByLanguage["typescript"])
}

func TestRepoStats_Empty(t *testing.T) {
	g := New()
	stats := graph_testutil.RepoStats(t, context.Background(), g)
	assert.Empty(t, stats)
}

func TestQueryRepoPrefixValues(t *testing.T) {
	g := New()
	g.AddNodeContext(context.Background(), makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA"))
	g.AddNodeContext(context.Background(), makeRepoNode("repoB/b.go::Bar", "Bar", basetypes.KindFunction, "repoB/b.go", "go", "repoB"))
	g.AddNodeContext(context.Background(), makeRepoNode("repoA/c.go::Baz", "Baz", basetypes.KindFunction, "repoA/c.go", "go", "repoA"))

	prefixes := graph_testutil.RepoPrefixValues(t, context.Background(), g)
	assert.Len(t, prefixes, 2)
	assert.ElementsMatch(t, []string{"repoA", "repoB"}, prefixes)
}

func TestQueryRepoPrefixValues_Empty(t *testing.T) {
	g := New()
	assert.Empty(t, graph_testutil.RepoPrefixValues(t, context.Background(), g))
}

func TestEvictFile_CleansByRepoIndex(t *testing.T) {
	g := New()
	n1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	n2 := makeRepoNode("repoA/b.go::Bar", "Bar", basetypes.KindFunction, "repoA/b.go", "go", "repoA")
	g.AddNodeContext(context.Background(), n1)
	g.AddNodeContext(context.Background(), n2)

	assert.Len(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA"), 2)

	g.EvictFileContext(context.Background(), "repoA/a.go")

	// Only n2 should remain in byRepo.
	repoNodes := graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA")
	require.Len(t, repoNodes, 1)
	assert.Equal(t, "Bar", repoNodes[0].Name)
}

func TestEvictFile_CleansByRepoIndex_LastNode(t *testing.T) {
	g := New()
	n := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	g.AddNodeContext(context.Background(), n)

	g.EvictFileContext(context.Background(), "repoA/a.go")

	assert.Empty(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA"))
	assert.Empty(t, graph_testutil.RepoPrefixValues(t, context.Background(), g))
}

// Feature: multi-repo-support, Property 7: Per-repo index correctness

// TestPropertyPerRepoIndexCorrectness verifies that the structured repository query returns exactly
// nodes with a matching RepoPrefix, and the union of all query results equals
// all nodes that have a RepoPrefix.
func TestPropertyPerRepoIndexCorrectness(t *testing.T) {
	t.Run("TwoRepos", func(t *testing.T) {
		g := New()
		n1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
		n2 := makeRepoNode("repoA/b.go::Bar", "Bar", basetypes.KindType, "repoA/b.go", "go", "repoA")
		n3 := makeRepoNode("repoB/c.go::Baz", "Baz", basetypes.KindMethod, "repoB/c.go", "go", "repoB")
		g.AddNodeContext(context.Background(), n1)
		g.AddNodeContext(context.Background(), n2)
		g.AddNodeContext(context.Background(), n3)

		// Repository filtering returns exactly matching nodes.
		repoA := graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA")
		assert.Len(t, repoA, 2)
		for _, n := range repoA {
			assert.Equal(t, "repoA", n.RepoPrefix)
		}

		repoB := graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoB")
		assert.Len(t, repoB, 1)
		assert.Equal(t, "repoB", repoB[0].RepoPrefix)

		// Union of all repository-filtered queries equals all nodes with RepoPrefix.
		prefixes := graph_testutil.RepoPrefixValues(t, context.Background(), g)
		unionIDs := make(map[string]bool)
		for _, p := range prefixes {
			for _, n := range graph_testutil.NodesByRepoPrefix(t, context.Background(), g, p) {
				unionIDs[n.ID] = true
			}
		}
		allNodes := graph_testutil.AllNodes(t, context.Background(), g)
		repoNodeIDs := make(map[string]bool)
		for _, n := range allNodes {
			if n.RepoPrefix != "" {
				repoNodeIDs[n.ID] = true
			}
		}
		assert.Equal(t, repoNodeIDs, unionIDs)
	})

	t.Run("FiveRepos_MultipleNodes", func(t *testing.T) {
		g := New()
		expected := make(map[string][]string)
		kinds := []basetypes.NodeKind{basetypes.KindFunction, basetypes.KindType, basetypes.KindMethod, basetypes.KindVariable}

		for i, prefix := range []string{"repoA", "repoB", "repoC", "repoD", "repoE"} {
			for j := 0; j < 3; j++ {
				id := prefix + "/" + string(rune('a'+j)) + ".go::Node" + string(rune('0'+j))
				n := makeRepoNode(id, "Node"+string(rune('0'+j)), kinds[(i+j)%len(kinds)], prefix+"/"+string(rune('a'+j))+".go", "go", prefix)
				g.AddNodeContext(context.Background(), n)
				expected[prefix] = append(expected[prefix], id)
			}
		}

		for prefix, wantIDs := range expected {
			got := graph_testutil.NodesByRepoPrefix(t, context.Background(), g, prefix)
			gotIDs := make([]string, len(got))
			for i, n := range got {
				gotIDs[i] = n.ID
				assert.Equal(t, prefix, n.RepoPrefix)
			}
			assert.ElementsMatch(t, wantIDs, gotIDs)
		}
	})

	t.Run("WithCrossRepoEdges", func(t *testing.T) {
		g := New()
		n1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
		n2 := makeRepoNode("repoB/b.go::Bar", "Bar", basetypes.KindFunction, "repoB/b.go", "go", "repoB")
		g.AddNodeContext(context.Background(), n1)
		g.AddNodeContext(context.Background(), n2)
		g.AddEdgeContext(context.Background(), &basetypes.Edge{From: n1.ID, To: n2.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", CrossRepo: true})

		// Edges don't affect repository-filtered node query correctness.
		assert.Len(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA"), 1)
		assert.Len(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoB"), 1)
	})
}

// Feature: multi-repo-support, Property 8: Repo eviction completeness

// TestPropertyRepoEvictionCompleteness verifies that after EvictRepo, nodes/edges
// of the evicted prefix are fully cleared, while other repositories remain unchanged.
func TestPropertyRepoEvictionCompleteness(t *testing.T) {
	t.Run("BasicEviction", func(t *testing.T) {
		g := New()
		n1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
		n2 := makeRepoNode("repoA/b.go::Bar", "Bar", basetypes.KindType, "repoA/b.go", "go", "repoA")
		n3 := makeRepoNode("repoB/c.go::Baz", "Baz", basetypes.KindMethod, "repoB/c.go", "go", "repoB")
		g.AddNodeContext(context.Background(), n1)
		g.AddNodeContext(context.Background(), n2)
		g.AddNodeContext(context.Background(), n3)
		g.AddEdgeContext(context.Background(), &basetypes.Edge{From: n1.ID, To: n3.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", CrossRepo: true})

		nodesRm, _, _ := g.EvictRepoContext(context.Background(), memoryTestRepositoryScope("repoA"))
		assert.Equal(t, 2, nodesRm)
		assert.Empty(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoA"))
		assert.Len(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "repoB"), 1)

		// No nodes with evicted prefix remain
		for _, n := range graph_testutil.AllNodes(t, context.Background(), g) {
			assert.NotEqual(t, "repoA", n.RepoPrefix)
		}

		// No edges reference evicted nodes
		for _, e := range graph_testutil.AllEdges(t, context.Background(), g) {
			assert.NotEqual(t, n1.ID, e.From)
			assert.NotEqual(t, n2.ID, e.From)
			assert.NotEqual(t, n1.ID, e.To)
			assert.NotEqual(t, n2.ID, e.To)
		}
	})

	t.Run("EvictMiddleRepo", func(t *testing.T) {
		g := New()
		nodes := map[string]*basetypes.Node{}
		for _, prefix := range []string{"alpha", "beta", "gamma"} {
			for i := 0; i < 3; i++ {
				id := prefix + "/f" + string(rune('0'+i)) + ".go::N"
				n := makeRepoNode(id, "N", basetypes.KindFunction, prefix+"/f"+string(rune('0'+i))+".go", "go", prefix)
				g.AddNodeContext(context.Background(), n)
				nodes[prefix+string(rune('0'+i))] = n
			}
		}

		otherCounts := map[string]int{
			"alpha": len(graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "alpha")),
			"gamma": len(graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "gamma")),
		}

		nodesRm, _, _ := g.EvictRepoContext(context.Background(), memoryTestRepositoryScope("beta"))
		assert.Equal(t, 3, nodesRm)
		assert.Empty(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "beta"))
		assert.Equal(t, otherCounts["alpha"], len(graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "alpha")))
		assert.Equal(t, otherCounts["gamma"], len(graph_testutil.NodesByRepoPrefix(t, context.Background(), g, "gamma")))
	})
}
