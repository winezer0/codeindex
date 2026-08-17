package graph_memory

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestGraphMutationPortWritesGraph(t *testing.T) {
	g := New()
	var mutations graph_store.GraphMutationPort = g

	mutations.AddBatch(
		[]*basetypes.Node{{ID: "caller", Name: "caller"}, {ID: "callee", Name: "callee"}},
		[]*basetypes.Edge{{From: "caller", To: "callee", Kind: basetypes.EdgeCalls}},
	)

	if got := graph_store.ReadNode(context.Background(), g, "caller"); got == nil {
		t.Fatal("mutation port did not persist caller node")
	}
	if got := graph_store.ReadOutEdges(context.Background(), g, "caller"); len(got) != 1 || got[0].To != "callee" {
		t.Fatalf("mutation port did not persist edge: %+v", got)
	}
	if !mutations.RemoveEdge("caller", "callee", basetypes.EdgeCalls) {
		t.Fatal("mutation port did not remove edge")
	}
}
