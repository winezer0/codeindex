package graph_sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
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
	stored.Source = basetypes.SourceStd
	stored.Confidence = 0.9
	stored.ConfidenceLabel = "high"
	stored.Origin = basetypes.OriginASTResolved
	stored.CrossRepo = true
	stored.Vias = "resolver.test"
	stored.Meta = map[string]any{"reason": "exact"}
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
	if got.Source != basetypes.SourceStd || got.Confidence != 0.9 || got.ConfidenceLabel != "high" ||
		got.Origin != basetypes.OriginASTResolved || !got.CrossRepo || got.Vias != "resolver.test" ||
		got.Meta["reason"] != "exact" {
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
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaGRPCStub}); err != nil {
		t.Fatal(err)
	}

	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("duplicate edge Via = %q, want %q", got.Vias, basetypes.ViaGRPCStub)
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
}

func TestAddEdgeUpdatesIncomingViaAfterConflict(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "incoming-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaGRPCStub}); err != nil {
		t.Fatal(err)
	}
	incoming := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaTemporalStub}
	if err := store.AddEdgeContext(ctx, incoming); err != nil {
		t.Fatal(err)
	}
	if incoming.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("incoming Via = %q, want %q", incoming.Vias, basetypes.ViaGRPCStub)
	}

	if err := store.PersistEdgeAttributesContext(ctx, incoming); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("persisted Via after conflict = %q, want %q", got.Vias, basetypes.ViaGRPCStub)
	}
}

func TestAddBatchUsesDeterministicViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "batch-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	first := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaTemporalStub}
	second := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaGRPCStub}
	if err := store.AddBatchContext(ctx, nil, []*basetypes.Edge{first, second}); err != nil {
		t.Fatal(err)
	}
	if first.Vias != basetypes.ViaTemporalStub || second.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("batch Via values = %q, %q; want incoming %q", first.Vias, second.Vias, basetypes.ViaGRPCStub)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("batch persisted Via = %q, want %q", got.Vias, basetypes.ViaGRPCStub)
	}
}

func TestReindexEdgeUsesStoredViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "reindex-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	old := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1, Vias: basetypes.ViaGRPCStub}
	conflict := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaGRPCStub}
	incoming := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaTemporalStub}
	if err := store.AddBatchContext(ctx, nil, []*basetypes.Edge{old, conflict}); err != nil {
		t.Fatal(err)
	}
	if err := store.ReindexEdgeByKeyContext(ctx, basetypes.EdgeKeyOf(old), incoming); err != nil {
		t.Fatal(err)
	}
	if incoming.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("reindexed incoming Via = %q, want %q", incoming.Vias, basetypes.ViaGRPCStub)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")
	if len(got) != 1 || got[0].To != "target" || got[0].Vias != basetypes.ViaGRPCStub {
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

	old := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1, Vias: basetypes.ViaGRPCStub}
	conflict := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaGRPCStub}
	incoming := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaTemporalStub}
	if err := store.AddBatchContext(ctx, nil, []*basetypes.Edge{old, conflict}); err != nil {
		t.Fatal(err)
	}
	oldKey := basetypes.EdgeKeyOf(old)
	if err := store.ReindexEdgesContext(ctx, []graph_store.EdgeReindex{{Edge: incoming, OldKey: &oldKey}}); err != nil {
		t.Fatal(err)
	}
	if incoming.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("batch reindexed incoming Via = %q, want %q", incoming.Vias, basetypes.ViaGRPCStub)
	}
}

func TestShadowBatchUsesDeterministicViaConflictPolicy(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "shadow-via.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	first := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaTemporalStub}
	second := &basetypes.Edge{From: "caller", To: "target", Kind: basetypes.EdgeCalls, Vias: basetypes.ViaGRPCStub}
	if err := store.BeginShadowLoadContext(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.AddShadowBatchContext(ctx, nil, []*basetypes.Edge{first, second}); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishShadowLoadContext(ctx); err != nil {
		t.Fatal(err)
	}
	if first.Vias != basetypes.ViaTemporalStub || second.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("shadow Via values = %q, %q; want incoming %q", first.Vias, second.Vias, basetypes.ViaGRPCStub)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Vias != basetypes.ViaGRPCStub {
		t.Fatalf("shadow persisted Via = %q, want %q", got.Vias, basetypes.ViaGRPCStub)
	}
}
