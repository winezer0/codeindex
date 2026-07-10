package resolver

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

func TestDebugNewFormat(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "internal/parser/languages/golang.go::GoExtractor.Extract", Kind: basetypes.KindMethod, Name: "Extract", FilePath: "internal/parser/languages/golang.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "internal/parser/treesitter.go::ParseFile", Kind: basetypes.KindFunction, Name: "ParseFile", FilePath: "internal/parser/treesitter.go", Language: "go"})

	toNode := basetypes.ToNode{NodeKind: basetypes.KindMethod, TypeName: "*", Method: "ParseFile"}.EncodeToNode()
	t.Logf("To string: %q", toNode)
	t.Logf("IsUnresolvedTarget: %v", repoutils.IsUnresolvedTarget(toNode))
	t.Logf("UnresolvedName: %q", repoutils.UnresolvedName(toNode))

	nodes := g.FindNodesByName("ParseFile")
	t.Logf("FindNodesByName(ParseFile) = %d nodes", len(nodes))
	for _, n := range nodes {
		t.Logf("  node: %s (Name: %s, Kind: %s, RepoPrefix: %q)", n.ID, n.Name, n.Kind, n.RepoPrefix)
	}

	callEdge := &basetypes.Edge{
		From:       "internal/parser/languages/golang.go::GoExtractor.Extract",
		To:         toNode,
		Kind:       basetypes.EdgeCalls,
		SourceFile: "internal/parser/languages/golang.go",
		Line:       94,
	}
	g.AddEdge(callEdge)

	count := 0
	for e := range g.EdgesWithUnresolvedTarget() {
		count++
		t.Logf("Pending edge: From=%s To=%s", e.From, e.To)
	}
	t.Logf("Pending edges: %d", count)

	r := New(g)
	stats := r.ResolveAll()
	t.Logf("Stats: Resolved=%d Unresolved=%d", stats.Resolved, stats.Unresolved)
	t.Logf("callEdge.To after: %q", callEdge.To)
}
