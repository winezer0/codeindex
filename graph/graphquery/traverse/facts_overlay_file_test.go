package traverse

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestOverlayFileSubGraph retains enriched facts and incoming edges without mutating storage.
func TestOverlayFileSubGraph(t *testing.T) {
	ctx := t.Context()
	base := graph_memory.New()
	for _, node := range []*basetypes.Node{{ID: "base", FilePath: "file.go"}, {ID: "outside", FilePath: "other.go"}} {
		if err := base.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	reader, err := newFactsOverlayReader(base, EnrichedFactSet{
		Nodes: []*basetypes.Node{{ID: "overlay", FilePath: "file.go"}},
		Edges: []*basetypes.Edge{{From: "outside", To: "overlay", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved}},
	})
	if err != nil {
		t.Fatal(err)
	}
	nodes, edges, err := reader.GetFileSubGraphContext(ctx, "file.go")
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, node := range nodes {
		ids = append(ids, node.ID)
	}
	if !reflect.DeepEqual(ids, []string{"base", "overlay"}) || len(edges) != 1 || edges[0].From != "outside" || edges[0].To != "overlay" {
		t.Fatalf("file graph: nodes=%v edges=%+v", ids, edges)
	}
	stored, err := base.GetFileNodesContext(ctx, "file.go")
	if err != nil || len(stored) != 1 || stored[0].ID != "base" {
		t.Fatalf("base changed: %v %v", stored, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := reader.GetFileSubGraphContext(canceled, "file.go"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	missing, err := newFactsOverlayReader(&contextOnlyReader{}, EnrichedFactSet{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := missing.ListImportBindingsInScopeContext(ctx, scope.CodeScope{}, "file.go"); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("missing imports: %v", err)
	}
	if _, err := reader.ListImportBindingsInScopeContext(canceled, scope.CodeScope{}, "file.go"); !errors.Is(err, context.Canceled) {
		t.Fatalf("import cancellation: %v", err)
	}
	invalid, err := newFactsOverlayReader(base, EnrichedFactSet{
		Edges: []*basetypes.Edge{{From: "outside", To: "base", Kind: basetypes.EdgeValueFlow}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := invalid.GetFileSubGraphContext(ctx, "file.go"); !errors.Is(err, graph_store.ErrEdgeOriginMissing) {
		t.Fatalf("missing edge provenance: %v", err)
	}
}
