package graph_sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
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
	stored.Via = "resolver.test"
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
		got.Origin != basetypes.OriginASTResolved || !got.CrossRepo || got.Via != "resolver.test" ||
		got.Meta["reason"] != "exact" {
		t.Fatalf("reopened edge attributes = %#v", got)
	}
}
