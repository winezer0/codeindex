package graph_memory

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryNodesByText(t *testing.T) {
	graph := New()
	node := &basetypes.Node{ID: "pkg::exec.go::Command", Kind: basetypes.KindFunction, Name: "Command"}
	if err := graph.AddNodeContext(context.Background(), node); err != nil {
		t.Fatalf("add node: %v", err)
	}
	nameOnly := &basetypes.Node{ID: "pkg::other.go::symbol", Kind: basetypes.KindFunction, Name: "NameOnly"}
	if err := graph.AddNodeContext(context.Background(), nameOnly); err != nil {
		t.Fatalf("add name-only node: %v", err)
	}

	nodes, err := graph.QueryNodesContext(context.Background(), graph_store.NodeQuery{Text: "exec.go"})
	if err != nil {
		t.Fatalf("query nodes: %v", err)
	}
	if len(nodes) != 1 || nodes[0].ID != node.ID {
		t.Fatalf("expected node matched by ID, got %+v", nodes)
	}
	nodes, err = graph.QueryNodesContext(context.Background(), graph_store.NodeQuery{Text: "NameOnly"})
	if err != nil {
		t.Fatalf("query name-only text: %v", err)
	}
	if len(nodes) != 0 {
		t.Fatalf("expected name-only text not to match, got %+v", nodes)
	}
}
