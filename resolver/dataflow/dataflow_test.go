package dataflow

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestMaterializeParamsRewritesArgEdgeToParam(t *testing.T) {
	tests := []struct {
		name string
		meta map[string]any
	}{
		{name: "argument position", meta: map[string]any{basetypes.MetaArgPosition: 0}},
		{name: "parser argument index", meta: map[string]any{basetypes.MetaArgIndex: 0}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := argumentMaterializeGraph(test.meta)

			MaterializeParams(graph)

			edges := graph.GetOutEdges("caller")
			if len(edges) != 1 || edges[0].To != "callee#param:x" {
				t.Fatalf("arg edge = %+v, want target callee#param:x", edges)
			}
		})
	}
}

func argumentMaterializeGraph(meta map[string]any) *graph_memory.Graph {
	graph := graph_memory.New()
	graph.AddBatch(
		[]*basetypes.Node{
			{ID: "caller", Kind: basetypes.KindFunction, Name: "caller"},
			{ID: "callee", Kind: basetypes.KindFunction, Name: "callee"},
			{ID: "callee#param:x", Kind: basetypes.KindParam, Name: "x", Meta: map[string]any{basetypes.MetaPosition: 0}},
		},
		[]*basetypes.Edge{
			{From: "callee#param:x", To: "callee", Kind: basetypes.EdgeParamOf},
			{From: "caller", To: "callee", Kind: basetypes.EdgeArgOf, Meta: meta},
		},
	)
	return graph
}

func TestMaterializeParamsRewritesReturnSource(t *testing.T) {
	tests := []struct {
		name string
		meta map[string]any
		want string
	}{
		{name: "explicit call-result marker", meta: map[string]any{
			basetypes.MetaReturnsToCall: true, basetypes.MetaCalleeTarget: "callee", basetypes.MetaCallLine: 7,
		}, want: "callee"},
		{name: "generic callee target", meta: map[string]any{
			basetypes.MetaCalleeTarget: "callee",
		}, want: "callee"},
		{name: "missing call evidence", meta: map[string]any{}, want: "caller"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := returnMaterializeGraph(test.meta)

			MaterializeParams(graph)

			edges := graph.GetInEdges("result")
			if len(edges) != 1 || edges[0].From != test.want || edges[0].Kind != basetypes.EdgeReturnsTo {
				t.Fatalf("return edges = %+v, want %s --returns_to--> result", edges, test.want)
			}
		})
	}
}

func returnMaterializeGraph(meta map[string]any) *graph_memory.Graph {
	graph := graph_memory.New()
	graph.AddBatch(
		[]*basetypes.Node{
			{ID: "caller", Kind: basetypes.KindFunction, Name: "caller"},
			{ID: "callee", Kind: basetypes.KindFunction, Name: "callee"},
			{ID: "result", Kind: basetypes.KindLocal, Name: "result"},
		},
		[]*basetypes.Edge{
			{From: "caller", To: "callee", Kind: basetypes.EdgeCalls, Line: 7},
			{From: "caller", To: "result", Kind: basetypes.EdgeReturnsTo, Line: 7, Meta: meta},
		},
	)
	return graph
}
