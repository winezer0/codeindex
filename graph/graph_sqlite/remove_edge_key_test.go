package graph_sqlite

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestRemoveEdgesByKeyContextRemovesOnlyExactEdge(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	edges := []*basetypes.Edge{
		{From: "caller", To: "target", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 10},
		{From: "caller", To: "target", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 20},
	}
	for _, edge := range edges {
		if err := store.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := store.RemoveEdgesByKeyContext(ctx, []basetypes.EdgeKey{basetypes.EdgeKeyOf(edges[0])})
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	remaining, err := graph_store.ReadAllEdgesStrict(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || remaining[0].Line != 20 {
		t.Fatalf("remaining edges = %#v", remaining)
	}
}
