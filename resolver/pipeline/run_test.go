package pipeline

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestRunResolvesUnresolvedCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "a.go"})
	g.AddNode(&basetypes.Node{ID: "target", Kind: basetypes.KindFunction, Name: "doStuff", FilePath: "b.go"})
	g.AddEdge(&basetypes.Edge{From: "caller", To: "UNRS::doStuff", Kind: basetypes.EdgeCalls})

	result := Run(Input{Graph: g})
	if result.Resolver == nil {
		t.Fatal("resolver was not returned")
	}
	edges := g.GetOutEdges("caller")
	if len(edges) == 0 || edges[0].To != "target" {
		t.Fatalf("call edge = %+v, want target", edges)
	}
}
