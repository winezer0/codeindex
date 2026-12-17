package graph_memory

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func metadataRewriteFixture(t testing.TB, count int) (*Graph, *basetypes.Node, *basetypes.Edge) {
	t.Helper()
	g := New()
	nodes := make([]*basetypes.Node, 0, count)
	edges := make([]*basetypes.Edge, 0, count-1)
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("n%06d", i)
		node := &basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFunction, Meta: map[string]any{"values": []string{"before", "owned"}}}
		nodes = append(nodes, node)
		if i > 0 {
			edges = append(edges, &basetypes.Edge{From: nodes[i-1].ID, To: id, Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved, Meta: map[string]any{"values": []string{"before", "owned"}}})
		}
	}
	if err := g.AddBatchContext(context.Background(), nodes, edges); err != nil {
		t.Fatal(err)
	}
	return g, nodes[0], g.getOutEdges(nodes[0].ID)[0]
}

func testMetadataRewrite(g *Graph, node *basetypes.Node, edge *basetypes.Edge) graph_store.GraphRewrite {
	n, e := graph_store.CloneNode(node), graph_store.CloneEdge(edge)
	n.Meta["values"] = []string{"after", "owned"}
	e.Meta["values"] = []string{"after", "owned"}
	return graph_store.GraphRewrite{
		ExpectedRevision: g.edgeMutGen.Load(), Nodes: []*basetypes.Node{n},
		Edges: basetypes.EdgeMutation{Replacements: []basetypes.EdgeReplacement{{OldKey: basetypes.EdgeKeyOf(edge), New: e}}},
	}
}

func TestMetadataRewriteChangesOnlyRequestedFacts(t *testing.T) {
	g, node, edge := metadataRewriteFixture(t, 4)
	untouched := g.getOutEdges(edge.To)[0]
	rewrite := testMetadataRewrite(g, node, edge)
	handled, err := g.tryMetadataGraphRewrite(t.Context(), rewrite)
	if !handled || err != nil {
		t.Fatalf("metadata rewrite = %v, %v", handled, err)
	}
	rewrite.Nodes[0].Meta["values"].([]string)[0] = "caller"
	rewrite.Edges.Replacements[0].New.Meta["values"].([]string)[0] = "caller"
	n, e := g.getNode(node.ID), g.getOutEdges(edge.From)[0]
	if n == node || e == edge || n.Meta["values"].([]string)[0] != "after" || e.Meta["values"].([]string)[0] != "after" {
		t.Fatal("published facts did not detach caller metadata")
	}
	if node.Meta["values"].([]string)[0] != "before" || edge.Meta["values"].([]string)[0] != "before" {
		t.Fatal("old fact changed")
	}
	if g.getInEdges(edge.To)[0] != e || g.getOutEdges(edge.To)[0] != untouched {
		t.Fatal("adjacency indexes did not preserve their shared edge and unrelated facts")
	}
	if g.edgeMutGen.Load() == rewrite.ExpectedRevision {
		t.Fatal("did not publish a new revision")
	}
}

func TestMetadataRewriteAbortOrFallbackBeforeWrite(t *testing.T) {
	for _, mode := range []string{"cancelled", "stale", "invalid-edge", "structural"} {
		t.Run(mode, func(t *testing.T) {
			g, node, edge := metadataRewriteFixture(t, 4)
			rewrite := testMetadataRewrite(g, node, edge)
			rev := rewrite.ExpectedRevision
			ctx := t.Context()
			switch mode {
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			case "stale":
				rewrite.ExpectedRevision--
			case "invalid-edge":
				rewrite.Edges.Replacements = append(rewrite.Edges.Replacements, rewrite.Edges.Replacements[0])
			case "structural":
				rewrite.Nodes[0].Name = "renamed"
			}
			handled, err := g.tryMetadataGraphRewrite(ctx, rewrite)
			if mode == "structural" && (handled || err != nil) || mode != "structural" && (!handled || err == nil) {
				t.Fatalf("unexpected result %v, %v", handled, err)
			}
			if g.edgeMutGen.Load() != rev || g.getNode(node.ID) != node || g.getOutEdges(edge.From)[0] != edge {
				t.Fatal("failed or unsupported sparse rewrite changed the graph")
			}
		})
	}
}

func BenchmarkSparseMetadataRewrite(b *testing.B) {
	for _, mode := range []string{"detached", "sparse"} {
		b.Run(mode, func(b *testing.B) {
			g, node, edge := metadataRewriteFixture(b, 4096)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				rewrite := testMetadataRewrite(g, node, edge)
				if mode == "detached" {
					if err := g.applyDetachedGraphRewrite(context.Background(), rewrite); err != nil {
						b.Fatal(err)
					}
				} else {
					handled, err := g.tryMetadataGraphRewrite(context.Background(), rewrite)
					if !handled || err != nil {
						b.Fatalf("metadata rewrite = %v, %v", handled, err)
					}
				}
			}
		})
	}
}
