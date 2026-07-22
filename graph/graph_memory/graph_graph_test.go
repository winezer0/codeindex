package graph_memory

import (
	"sync"
	"testing"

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
	g.AddNode(n)

	assert.Equal(t, n, g.GetNode("a.go::Foo"))
	assert.Equal(t, n, g.GetNodeByQualName("pkg.Foo"))
	assert.Equal(t, []*basetypes.Node{n}, g.FindNodesByName("Foo"))
	assert.Equal(t, []*basetypes.Node{n}, g.GetFileNodes("a.go"))
	assert.Nil(t, g.GetNode("nonexistent"))
}

func TestAddAndGetEdge(t *testing.T) {
	g := New()
	n1 := makeNode("a.go::Foo", "Foo", basetypes.KindFunction, "a.go", "go")
	n2 := makeNode("b.go::Bar", "Bar", basetypes.KindFunction, "b.go", "go")
	g.AddNode(n1)
	g.AddNode(n2)

	e := &basetypes.Edge{From: n1.ID, To: n2.ID, Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 5}
	g.AddEdge(e)

	out := g.GetOutEdges(n1.ID)
	require.Len(t, out, 1)
	assert.Equal(t, basetypes.EdgeCalls, out[0].Kind)

	in := g.GetInEdges(n2.ID)
	require.Len(t, in, 1)
	assert.Equal(t, n1.ID, in[0].From)
}

func TestEvictFile(t *testing.T) {
	g := New()
	n1 := makeNode("a.go::Foo", "Foo", basetypes.KindFunction, "a.go", "go")
	n2 := makeNode("a.go::Bar", "Bar", basetypes.KindFunction, "a.go", "go")
	n3 := makeNode("b.go::Baz", "Baz", basetypes.KindFunction, "b.go", "go")
	g.AddNode(n1)
	g.AddNode(n2)
	g.AddNode(n3)

	g.AddEdge(&basetypes.Edge{From: n1.ID, To: n3.ID, Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 1})
	g.AddEdge(&basetypes.Edge{From: n3.ID, To: n2.ID, Kind: basetypes.EdgeCalls, SourceFile: "b.go", Line: 2})

	nodesRm, edgesRm := g.EvictFile("a.go")
	assert.Equal(t, 2, nodesRm)
	assert.Equal(t, 2, edgesRm) // both edges reference evicted node IDs

	assert.Nil(t, g.GetNode("a.go::Foo"))
	assert.Nil(t, g.GetNode("a.go::Bar"))
	assert.NotNil(t, g.GetNode("b.go::Baz"))

	// Edge from b.go to a.go::Bar should also be cleaned from inEdges.
	assert.Empty(t, g.GetOutEdges("a.go::Foo"))
}

func TestEvictFile_NoNodes(t *testing.T) {
	g := New()
	n, e := g.EvictFile("nonexistent.go")
	assert.Equal(t, 0, n)
	assert.Equal(t, 0, e)
}

func TestNodeAndEdgeCount(t *testing.T) {
	g := New()
	g.AddNode(makeNode("a.go::A", "A", basetypes.KindFunction, "a.go", "go"))
	g.AddNode(makeNode("b.go::B", "B", basetypes.KindType, "b.go", "go"))
	g.AddEdge(&basetypes.Edge{From: "a.go::A", To: "b.go::B", Kind: basetypes.EdgeReferences, SourceFile: "a.go", Line: 1})

	assert.Equal(t, 2, g.NodeCount())
	assert.Equal(t, 1, g.EdgeCount())
}

func TestStats(t *testing.T) {
	g := New()
	g.AddNode(makeNode("a.go::A", "A", basetypes.KindFunction, "a.go", "go"))
	g.AddNode(makeNode("b.go::B", "B", basetypes.KindType, "b.go", "go"))
	g.AddNode(makeNode("c.ts::C", "C", basetypes.KindFunction, "c.ts", "typescript"))
	g.AddEdge(&basetypes.Edge{From: "a.go::A", To: "b.go::B", Kind: basetypes.EdgeReferences, SourceFile: "a.go", Line: 1})

	s := g.Stats()
	assert.Equal(t, 3, s.TotalNodes)
	assert.Equal(t, 1, s.TotalEdges)
	assert.Equal(t, 2, s.ByKind["function"])
	assert.Equal(t, 1, s.ByKind["type"])
	assert.Equal(t, 2, s.ByLanguage["go"])
	assert.Equal(t, 1, s.ByLanguage["typescript"])
}

func TestAllNodesAndEdges(t *testing.T) {
	g := New()
	g.AddNode(makeNode("a.go::A", "A", basetypes.KindFunction, "a.go", "go"))
	g.AddNode(makeNode("b.go::B", "B", basetypes.KindFunction, "b.go", "go"))
	g.AddEdge(&basetypes.Edge{From: "a.go::A", To: "b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 1})

	assert.Len(t, g.AllNodes(), 2)
	assert.Len(t, g.AllEdges(), 1)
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
			g.AddNode(n)
		}(i)
	}

	// Concurrent readers.
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = g.NodeCount()
			_ = g.GetFileNodes("file.go")
			_ = g.Stats()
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
	return &basetypes.Node{
		ID:         id,
		Kind:       kind,
		Name:       name,
		QualName:   repo + "." + name,
		FilePath:   file,
		StartLine:  1,
		EndLine:    10,
		Language:   lang,
		RepoPrefix: repo,
	}
}

func TestAddNode_ByRepoIndex(t *testing.T) {
	g := New()
	n1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	n2 := makeRepoNode("repoB/b.go::Bar", "Bar", basetypes.KindFunction, "repoB/b.go", "go", "repoB")
	n3 := makeRepoNode("repoA/c.go::Baz", "Baz", basetypes.KindType, "repoA/c.go", "go", "repoA")
	g.AddNode(n1)
	g.AddNode(n2)
	g.AddNode(n3)

	repoANodes := g.GetRepoNodes("repoA")
	assert.Len(t, repoANodes, 2)
	repoBNodes := g.GetRepoNodes("repoB")
	assert.Len(t, repoBNodes, 1)
	assert.Equal(t, "Bar", repoBNodes[0].Name)
}

func TestAddNode_EmptyPkgName(t *testing.T) {
	g := New()
	n := makeNode("a.go::Foo", "Foo", basetypes.KindFunction, "a.go", "go")
	g.AddNode(n)

	// Nodes without PkgName should not appear in byRepo.
	assert.Empty(t, g.GetRepoNodes(""))
	assert.Empty(t, g.RepoPrefixes())
}

func TestGetRepoNodes_ReturnsCopy(t *testing.T) {
	g := New()
	n := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	g.AddNode(n)

	nodes := g.GetRepoNodes("repoA")
	nodes[0] = nil // mutate the returned slice
	assert.NotNil(t, g.GetRepoNodes("repoA")[0], "GetRepoNodes should return a copy")
}

func TestGetRepoNodes_NotFound(t *testing.T) {
	g := New()
	assert.Empty(t, g.GetRepoNodes("nonexistent"))
}

func TestEvictRepo(t *testing.T) {
	g := New()
	nA1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	nA2 := makeRepoNode("repoA/a.go::Bar", "Bar", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	nB1 := makeRepoNode("repoB/b.go::Baz", "Baz", basetypes.KindFunction, "repoB/b.go", "go", "repoB")
	g.AddNode(nA1)
	g.AddNode(nA2)
	g.AddNode(nB1)

	// Edges: intra-repoA, cross-repo A→B, intra-repoB self-ref
	g.AddEdge(&basetypes.Edge{From: nA1.ID, To: nA2.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 1})
	g.AddEdge(&basetypes.Edge{From: nA1.ID, To: nB1.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 2, CrossRepo: true})
	g.AddEdge(&basetypes.Edge{From: nB1.ID, To: nA2.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoB/b.go", Line: 3, CrossRepo: true})

	nodesRm, edgesRm := g.EvictRepo("repoA")
	assert.Equal(t, 2, nodesRm)
	assert.Equal(t, 3, edgesRm) // all 3 edges reference repoA nodes

	// repoA nodes gone.
	assert.Nil(t, g.GetNode("repoA/a.go::Foo"))
	assert.Nil(t, g.GetNode("repoA/a.go::Bar"))
	assert.Empty(t, g.GetRepoNodes("repoA"))

	// repoB node still present.
	assert.NotNil(t, g.GetNode("repoB/b.go::Baz"))
	assert.Len(t, g.GetRepoNodes("repoB"), 1)

	// byName cleaned for evicted nodes.
	assert.Empty(t, g.FindNodesByName("Foo"))
	assert.Empty(t, g.FindNodesByName("Bar"))
	assert.Len(t, g.FindNodesByName("Baz"), 1)

	// byFile cleaned for evicted nodes.
	assert.Empty(t, g.GetFileNodes("repoA/a.go"))
	assert.Len(t, g.GetFileNodes("repoB/b.go"), 1)
}

func TestEvictRepo_NoNodes(t *testing.T) {
	g := New()
	n, e := g.EvictRepo("nonexistent")
	assert.Equal(t, 0, n)
	assert.Equal(t, 0, e)
}

func TestEvictRepo_QualNameCleaned(t *testing.T) {
	g := New()
	n := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	g.AddNode(n)

	assert.NotNil(t, g.GetNodeByQualName("repoA.Foo"))
	g.EvictRepo("repoA")
	assert.Nil(t, g.GetNodeByQualName("repoA.Foo"))
}

func TestRepoStats(t *testing.T) {
	g := New()
	g.AddNode(makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA"))
	g.AddNode(makeRepoNode("repoA/b.go::Bar", "Bar", basetypes.KindType, "repoA/b.go", "go", "repoA"))
	g.AddNode(makeRepoNode("repoB/c.ts::Baz", "Baz", basetypes.KindFunction, "repoB/c.ts", "typescript", "repoB"))

	// Edge from repoA node.
	g.AddEdge(&basetypes.Edge{From: "repoA/a.go::Foo", To: "repoA/b.go::Bar", Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 1})
	// Cross-repo edge from repoA to repoB.
	g.AddEdge(&basetypes.Edge{From: "repoA/a.go::Foo", To: "repoB/c.ts::Baz", Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", Line: 2, CrossRepo: true})

	stats := g.RepoStats()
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
	stats := g.RepoStats()
	assert.Empty(t, stats)
}

func TestRepoPrefixes(t *testing.T) {
	g := New()
	g.AddNode(makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA"))
	g.AddNode(makeRepoNode("repoB/b.go::Bar", "Bar", basetypes.KindFunction, "repoB/b.go", "go", "repoB"))
	g.AddNode(makeRepoNode("repoA/c.go::Baz", "Baz", basetypes.KindFunction, "repoA/c.go", "go", "repoA"))

	prefixes := g.RepoPrefixes()
	assert.Len(t, prefixes, 2)
	assert.ElementsMatch(t, []string{"repoA", "repoB"}, prefixes)
}

func TestRepoPrefixes_Empty(t *testing.T) {
	g := New()
	assert.Empty(t, g.RepoPrefixes())
}

func TestEvictFile_CleansByRepoIndex(t *testing.T) {
	g := New()
	n1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	n2 := makeRepoNode("repoA/b.go::Bar", "Bar", basetypes.KindFunction, "repoA/b.go", "go", "repoA")
	g.AddNode(n1)
	g.AddNode(n2)

	assert.Len(t, g.GetRepoNodes("repoA"), 2)

	g.EvictFile("repoA/a.go")

	// Only n2 should remain in byRepo.
	repoNodes := g.GetRepoNodes("repoA")
	require.Len(t, repoNodes, 1)
	assert.Equal(t, "Bar", repoNodes[0].Name)
}

func TestEvictFile_CleansByRepoIndex_LastNode(t *testing.T) {
	g := New()
	n := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
	g.AddNode(n)

	g.EvictFile("repoA/a.go")

	assert.Empty(t, g.GetRepoNodes("repoA"))
	assert.Empty(t, g.RepoPrefixes())
}

// Feature: multi-repo-support, Property 7: Per-repo index correctness

// TestPropertyPerRepoIndexCorrectness verifies that GetRepoNodes returns exactly
// nodes with a matching RepoPrefix, and the union of all GetRepoNodes results equals
// all nodes that have a RepoPrefix.
func TestPropertyPerRepoIndexCorrectness(t *testing.T) {
	t.Run("TwoRepos", func(t *testing.T) {
		g := New()
		n1 := makeRepoNode("repoA/a.go::Foo", "Foo", basetypes.KindFunction, "repoA/a.go", "go", "repoA")
		n2 := makeRepoNode("repoA/b.go::Bar", "Bar", basetypes.KindType, "repoA/b.go", "go", "repoA")
		n3 := makeRepoNode("repoB/c.go::Baz", "Baz", basetypes.KindMethod, "repoB/c.go", "go", "repoB")
		g.AddNode(n1)
		g.AddNode(n2)
		g.AddNode(n3)

		// GetRepoNodes returns exactly matching nodes
		repoA := g.GetRepoNodes("repoA")
		assert.Len(t, repoA, 2)
		for _, n := range repoA {
			assert.Equal(t, "repoA", n.RepoPrefix)
		}

		repoB := g.GetRepoNodes("repoB")
		assert.Len(t, repoB, 1)
		assert.Equal(t, "repoB", repoB[0].RepoPrefix)

		// Union of all GetRepoNodes equals all nodes with RepoPrefix
		prefixes := g.RepoPrefixes()
		unionIDs := make(map[string]bool)
		for _, p := range prefixes {
			for _, n := range g.GetRepoNodes(p) {
				unionIDs[n.ID] = true
			}
		}
		allNodes := g.AllNodes()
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
				g.AddNode(n)
				expected[prefix] = append(expected[prefix], id)
			}
		}

		for prefix, wantIDs := range expected {
			got := g.GetRepoNodes(prefix)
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
		g.AddNode(n1)
		g.AddNode(n2)
		g.AddEdge(&basetypes.Edge{From: n1.ID, To: n2.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", CrossRepo: true})

		// Edices don't affect GetRepoNodes correctness
		assert.Len(t, g.GetRepoNodes("repoA"), 1)
		assert.Len(t, g.GetRepoNodes("repoB"), 1)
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
		g.AddNode(n1)
		g.AddNode(n2)
		g.AddNode(n3)
		g.AddEdge(&basetypes.Edge{From: n1.ID, To: n3.ID, Kind: basetypes.EdgeCalls, SourceFile: "repoA/a.go", CrossRepo: true})

		nodesRm, _ := g.EvictRepo("repoA")
		assert.Equal(t, 2, nodesRm)
		assert.Empty(t, g.GetRepoNodes("repoA"))
		assert.Len(t, g.GetRepoNodes("repoB"), 1)

		// No nodes with evicted prefix remain
		for _, n := range g.AllNodes() {
			assert.NotEqual(t, "repoA", n.RepoPrefix)
		}

		// No edges reference evicted nodes
		for _, e := range g.AllEdges() {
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
				g.AddNode(n)
				nodes[prefix+string(rune('0'+i))] = n
			}
		}

		otherCounts := map[string]int{
			"alpha": len(g.GetRepoNodes("alpha")),
			"gamma": len(g.GetRepoNodes("gamma")),
		}

		nodesRm, _ := g.EvictRepo("beta")
		assert.Equal(t, 3, nodesRm)
		assert.Empty(t, g.GetRepoNodes("beta"))
		assert.Equal(t, otherCounts["alpha"], len(g.GetRepoNodes("alpha")))
		assert.Equal(t, otherCounts["gamma"], len(g.GetRepoNodes("gamma")))
	})
}
