package calltarget

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolverEdgeOrderMatchesLegacy verifies exact pointer order, stable ties and fresh keys after mutations.
func TestResolverEdgeOrderMatchesLegacy(t *testing.T) {
	edges := edgeOrderFixture(500)
	edges = append(edges, nil, edges[0], &basetypes.Edge{From: edges[0].From, To: edges[0].To, Kind: edges[0].Kind, SourceFile: edges[0].SourceFile, Line: edges[0].Line})
	for range 2 {
		want := slices.Clone(edges)
		sort.SliceStable(want, func(i, j int) bool { return resolverEdgeKey(want[i]) < resolverEdgeKey(want[j]) })
		got := slices.Clone(edges)
		sortResolverEdges(got)
		if !slices.Equal(want, got) {
			t.Fatal("cached sort changed the legacy stable pointer ordering")
		}
		edges[0].To = "changed-target"
	}
}

// edgeOrderFixture creates a deterministic unsorted collection without shared mutable metadata.
func edgeOrderFixture(count int) []*basetypes.Edge {
	edges := make([]*basetypes.Edge, count)
	for i := range edges {
		edges[i] = &basetypes.Edge{From: fmt.Sprintf("caller-%05d", i%73), To: fmt.Sprintf("target-%05d", i%97), Kind: basetypes.EdgeCalls, SourceFile: "src/controllers/handler.go", Line: i % 251}
	}
	rand.New(rand.NewPCG(17, 29)).Shuffle(len(edges), func(i, j int) { edges[i], edges[j] = edges[j], edges[i] })
	return edges
}

// BenchmarkResolverEdgeOrder compares the unchanged ordering protocol with the previous comparator.
func BenchmarkResolverEdgeOrder(b *testing.B) {
	edges := edgeOrderFixture(10000)
	for _, cached := range []bool{false, true} {
		b.Run(fmt.Sprintf("cached=%t", cached), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				input := slices.Clone(edges)
				if cached {
					sortResolverEdges(input)
				} else {
					sort.SliceStable(input, func(i, j int) bool { return resolverEdgeKey(input[i]) < resolverEdgeKey(input[j]) })
				}
			}
		})
	}
}

// TestResolverNodeOrderMatchesLegacy verifies exact pointer order and recomputation after mutation.
func TestResolverNodeOrderMatchesLegacy(t *testing.T) {
	nodes := []*basetypes.Node{
		{ID: "same", Kind: basetypes.KindFunction, FilePath: "src\\a.go"},
		{ID: "same", Kind: basetypes.KindFunction, FilePath: "src/a.go"},
		{ID: "a", Kind: basetypes.KindMethod, FilePath: "src/b.go"},
		nil, {ID: "a", Kind: basetypes.KindFunction},
	}
	for range 2 {
		want := slices.Clone(nodes)
		sort.SliceStable(want, func(i, j int) bool { return resolverNodeKey(want[i]) < resolverNodeKey(want[j]) })
		got := slices.Clone(nodes)
		sortResolverNodes(got)
		if !slices.Equal(want, got) {
			t.Fatal("node sort changed the legacy stable pointer ordering")
		}
		ctx := &ResolverContext{
			nodesByName: map[string][]*basetypes.Node{"name": slices.Clone(nodes)},
			dirIndex:    map[string][]*basetypes.Node{"src": slices.Clone(nodes)},
			depModuleIndex: map[string][]depModuleEntry{"repo": {
				{modulePath: "b", node: nodes[0]}, {modulePath: "a", node: nodes[1]},
				{modulePath: "a", node: nodes[2]}, {modulePath: "a", node: nil},
			}},
		}
		modules := slices.Clone(ctx.depModuleIndex["repo"])
		sort.SliceStable(modules, func(i, j int) bool {
			if modules[i].modulePath != modules[j].modulePath {
				return modules[i].modulePath < modules[j].modulePath
			}
			return resolverNodeKey(modules[i].node) < resolverNodeKey(modules[j].node)
		})
		sortResolverContext(ctx)
		if !slices.Equal(want, ctx.nodesByName["name"]) || !slices.Equal(want, ctx.dirIndex["src"]) || !slices.Equal(modules, ctx.depModuleIndex["repo"]) {
			t.Fatal("context sorting changed legacy candidate order")
		}
		nodes[0].ID = "changed"
	}
}

// BenchmarkResolverNodeOrder measures the current candidate sorting allocation cost.
func BenchmarkResolverNodeOrder(b *testing.B) {
	nodes := make([]*basetypes.Node, 10000)
	for i := range nodes {
		nodes[i] = &basetypes.Node{ID: fmt.Sprintf("node-%05d", i%973), Kind: basetypes.KindFunction, FilePath: "src/controllers/handler.go"}
	}
	rand.New(rand.NewPCG(17, 29)).Shuffle(len(nodes), func(i, j int) { nodes[i], nodes[j] = nodes[j], nodes[i] })
	b.ReportAllocs()
	for b.Loop() {
		input := slices.Clone(nodes)
		sortResolverNodes(input)
	}
}
