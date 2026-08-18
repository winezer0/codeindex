package graph_memory

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/parser/basetypes"
)

func TestPersistEdgeAttributesKeepsLiveEdgeChanges(t *testing.T) {
	ctx := context.Background()
	store := New()
	edge := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls}
	if err := store.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	edge.Source = basetypes.SourceDep
	edge.Confidence = 0.75
	edge.Origin = basetypes.OriginLSPResolved
	edge.Meta = map[string]any{"reason": "resolved"}
	if err := store.PersistEdgeAttributesContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Source != basetypes.SourceDep || got.Confidence != 0.75 || got.Origin != basetypes.OriginLSPResolved || got.Meta["reason"] != "resolved" {
		t.Fatalf("live edge attributes = %#v", got)
	}
}
