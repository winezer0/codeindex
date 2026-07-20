package dataflow

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestMaterializeParamsRewritesArgEdgeToParam(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller"})
	g.AddNode(&basetypes.Node{ID: "callee", Kind: basetypes.KindFunction, Name: "Callee"})
	g.AddNode(&basetypes.Node{
		ID:   "callee#param:x",
		Kind: basetypes.KindParam,
		Meta: map[string]any{basetypes.MetaPosition: 0},
	})
	g.AddEdge(&basetypes.Edge{From: "callee#param:x", To: "callee", Kind: basetypes.EdgeParamOf})
	g.AddEdge(&basetypes.Edge{
		From: "caller",
		To:   "callee",
		Kind: basetypes.EdgeArgOf,
		Meta: map[string]any{basetypes.MetaArgPosition: 0},
	})

	MaterializeParams(g)

	edges := g.GetOutEdges("caller")
	if len(edges) != 1 || edges[0].To != "callee#param:x" {
		t.Fatalf("arg edge = %+v, want target callee#param:x", edges)
	}
}
