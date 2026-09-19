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
	edge.TargetModuleClass = basetypes.ModuleDependency
	edge.ResolutionState = basetypes.ResolutionExternal
	edge.Origin = basetypes.OriginLSPResolved
	edge.Meta = map[string]any{"reason": "resolved"}
	if err := store.PersistEdgeAttributesContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.TargetModuleClass != basetypes.ModuleDependency || got.ResolutionState != basetypes.ResolutionExternal || got.Origin != basetypes.OriginLSPResolved || got.Meta["reason"] != "resolved" {
		t.Fatalf("live edge attributes = %#v", got)
	}
}
func TestAddEdgePreservesViaWhenDuplicateIncomingEdgeOmitsIt(t *testing.T) {
	ctx := context.Background()
	store := New()
	first := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}}
	second := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls}
	if err := store.AddEdgeContext(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := store.AddEdgeContext(ctx, second); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if len(got.Vias) != 1 || got.Vias[0] != basetypes.ViaGRPCStub {
		t.Fatalf("duplicate edge Vias = %#v, want %q", got.Vias, basetypes.ViaGRPCStub)
	}
}

func TestAddEdgePreservesAuthoritativeFrameworkBinding(t *testing.T) {
	ctx := context.Background()
	store := New()
	first := &basetypes.Edge{From: "route", To: "handler", Kind: basetypes.EdgeProvides}
	first.Meta = basetypes.ApplyFrameworkBinding(nil, basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingRoute, RegistrationID: "routes.go:7:/unsafe/dig",
		RuntimeEntryID: "handler", SourceContractID: "route", TargetCallableID: "handler",
		Status: basetypes.FrameworkBindingAuthoritative, Evidence: "router_ast",
	})
	if err := store.AddEdgeContext(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "route", To: "handler", Kind: basetypes.EdgeProvides}); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "route")[0]
	binding, ok := basetypes.FrameworkBindingFromMeta(got.Meta)
	if !ok || !binding.Valid() || binding.Status != basetypes.FrameworkBindingAuthoritative {
		t.Fatalf("framework binding = %#v, ok=%v", binding, ok)
	}
}
func TestAddEdgeUsesDeterministicViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store := New()
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaTemporalStub}}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}}); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if len(got.Vias) != 2 || got.Vias[0] != basetypes.ViaGRPCStub || got.Vias[1] != basetypes.ViaTemporalStub {
		t.Fatalf("conflicting Vias = %#v", got.Vias)
	}
	if len(got.Meta) != 0 {
		t.Fatalf("Via conflict must not create metadata: %#v", got.Meta)
	}
}
func TestPersistEdgeAttributesMergesViasIntoStoredEdge(t *testing.T) {
	ctx := context.Background()
	store := New()
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{
		From: "caller", To: "target", Kind: basetypes.EdgeCalls,
		Vias: []string{basetypes.ViaGRPCStub},
	}); err != nil {
		t.Fatal(err)
	}
	incoming := &basetypes.Edge{
		From: "caller", To: "target", Kind: basetypes.EdgeCalls,
		Vias: []string{basetypes.ViaTemporalStub},
	}
	if err := store.PersistEdgeAttributesContext(ctx, incoming); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if len(got.Vias) != 2 || got.Vias[0] != basetypes.ViaGRPCStub || got.Vias[1] != basetypes.ViaTemporalStub {
		t.Fatalf("persisted Vias = %#v", got.Vias)
	}
}
