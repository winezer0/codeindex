package graph_sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestPersistEdgeAttributesSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "attributes.sqlite")
	store, err := graph_sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7}
	if err := store.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	stored := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	stored.TargetModuleClass = basetypes.ModuleStandardLibrary
	stored.ResolutionState = basetypes.ResolutionExternal
	stored.TargetRelation = basetypes.RelationExternalModule
	stored.ResolutionEvidence = basetypes.EvidenceExplicitImport
	stored.CallBoundaryKind = basetypes.CallBoundaryNative
	stored.Origin = basetypes.OriginASTResolved
	stored.CrossRepo = true
	stored.Vias = []string{"resolver.test"}
	stored.Meta = map[string]any{
		"reason":                     "exact",
		basetypes.MetaResolverReason: "speculative_dispatch",
		basetypes.MetaSemanticSource: "java-lsp",
	}
	if err := store.PersistEdgeAttributesContext(ctx, stored); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = graph_sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.TargetModuleClass != basetypes.ModuleStandardLibrary || got.ResolutionState != basetypes.ResolutionExternal ||
		got.TargetRelation != basetypes.RelationExternalModule || got.ResolutionEvidence != basetypes.EvidenceExplicitImport || got.CallBoundaryKind != basetypes.CallBoundaryNative ||
		got.Origin != basetypes.OriginASTResolved || !got.CrossRepo || len(got.Vias) != 1 || got.Vias[0] != "resolver.test" ||
		got.Meta["reason"] != "exact" || got.Meta[basetypes.MetaResolverReason] != "speculative_dispatch" || got.Meta[basetypes.MetaSemanticSource] != "java-lsp" {
		t.Fatalf("reopened edge attributes = %#v", got)
	}
}
func TestAddEdgePromotesViaFromDuplicate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "duplicate-via.sqlite")
	store, err := graph_sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}}); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if len(got.Vias) != 1 || got.Vias[0] != basetypes.ViaGRPCStub {
		t.Fatalf("duplicate edge Vias = %#v, want %q", got.Vias, basetypes.ViaGRPCStub)
	}
}

func TestAddEdgePreservesAuthoritativeFrameworkBinding(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "framework-binding.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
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
	path := filepath.Join(t.TempDir(), "conflicting-via.sqlite")
	store, err := graph_sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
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
}
func TestAddEdgeUpdatesIncomingViaAfterConflict(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "incoming-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}}); err != nil {
		t.Fatal(err)
	}
	incoming := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaTemporalStub}}
	if err := store.AddEdgeContext(ctx, incoming); err != nil {
		t.Fatal(err)
	}
	if err := store.PersistEdgeAttributesContext(ctx, incoming); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if len(got.Vias) != 2 {
		t.Fatalf("persisted Vias after conflict = %#v", got.Vias)
	}
}
func TestAddBatchUsesDeterministicViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "batch-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	first := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaTemporalStub}}
	second := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}}
	if err := store.AddBatchContext(ctx, nil, []*basetypes.Edge{first, second}); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if len(got.Vias) != 2 {
		t.Fatalf("batch persisted Vias = %#v", got.Vias)
	}
}
func TestReindexEdgeUsesStoredViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "reindex-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	old := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1, Vias: []string{basetypes.ViaGRPCStub}}
	conflict := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}}
	incoming := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaTemporalStub}}
	if err := store.AddBatchContext(ctx, nil, []*basetypes.Edge{old, conflict}); err != nil {
		t.Fatal(err)
	}
	if err := store.ReindexEdgeByKeyContext(ctx, basetypes.EdgeKeyOf(old), incoming); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")
	if len(got) != 1 || got[0].To != "target" || len(got[0].Vias) != 2 {
		t.Fatalf("reindexed edges = %#v", got)
	}
}
func TestReindexEdgesUsesStoredViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "reindex-batch-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	old := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1, Vias: []string{basetypes.ViaGRPCStub}}
	conflict := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}}
	incoming := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaTemporalStub}}
	if err := store.AddBatchContext(ctx, nil, []*basetypes.Edge{old, conflict}); err != nil {
		t.Fatal(err)
	}
	oldKey := basetypes.EdgeKeyOf(old)
	if err := store.ReindexEdgesContext(ctx, []graph_store.EdgeReindex{{Edge: incoming, OldKey: &oldKey}}); err != nil {
		t.Fatal(err)
	}
}
func TestReindexEdgesAllowsAtomicTargetSwap(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "reindex-swap.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	first := &basetypes.Edge{From: "caller", To: "first", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1}
	second := &basetypes.Edge{From: "caller", To: "second", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1}
	if err := store.AddBatchContext(ctx, nil, []*basetypes.Edge{first, second}); err != nil {
		t.Fatal(err)
	}
	firstUpdate, changed := graph_store.RetargetEdge(first, "second")
	if !changed {
		t.Fatal("first target did not change")
	}
	secondUpdate, changed := graph_store.RetargetEdge(second, "first")
	if !changed {
		t.Fatal("second target did not change")
	}
	if err := store.ReindexEdgesContext(ctx, []graph_store.EdgeReindex{firstUpdate, secondUpdate}); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")
	if len(got) != 2 {
		t.Fatalf("swapped edges = %#v", got)
	}
	seen := map[string]bool{}
	for _, edge := range got {
		seen[edge.To] = true
	}
	if !seen["second"] || !seen["first"] {
		t.Fatalf("swapped targets = %#v", seen)
	}
}
func TestShadowBatchUsesDeterministicViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "shadow-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	first := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaTemporalStub}}
	second := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}}
	if err := store.BeginShadowLoadContext(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.AddShadowBatchContext(ctx, nil, []*basetypes.Edge{first, second}); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishShadowLoadContext(ctx); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if len(got.Vias) != 2 {
		t.Fatalf("shadow persisted Vias = %#v", got.Vias)
	}
}
