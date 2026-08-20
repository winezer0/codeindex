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

func TestAddEdgePreservesViaWhenDuplicateIncomingEdgeOmitsIt(t *testing.T) {
	ctx := context.Background()
	store := New()
	first := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaGRPCStub}
	second := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls}

	if err := store.AddEdgeContext(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := store.AddEdgeContext(ctx, second); err != nil {
		t.Fatal(err)
	}

	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("duplicate edge Via = %q, want %q", got.Vias, basetypes.ViaGRPCStub)
	}
}

func TestAddEdgeUsesDeterministicViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store := New()
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaTemporalStub}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaGRPCStub}); err != nil {
		t.Fatal(err)
	}

	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("conflicting Via = %q, want %q", got.Vias, basetypes.ViaGRPCStub)
	}
	if len(got.Meta) != 0 {
		t.Fatalf("Via conflict must not create metadata: %#v", got.Meta)
	}
}
