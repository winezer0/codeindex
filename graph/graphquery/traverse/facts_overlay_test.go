package traverse

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestGraphViewFactsOverlayDoesNotMutateBase(t *testing.T) {
	ctx := context.Background()
	base := graph_memory.New()
	for _, node := range []*basetypes.Node{{ID: "a", Name: "a"}, {ID: "b", Name: "b"}} {
		if err := base.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	baseEdge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved}
	if err := base.AddEdgeContext(ctx, baseEdge); err != nil {
		t.Fatal(err)
	}
	facts := EnrichedFactSet{
		Revision: "r2", CandidateKey: "fn", Nodes: []*basetypes.Node{{ID: "c", Name: "c"}},
		Edges: []*basetypes.Edge{{From: "b", To: "c", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTInferred}},
	}
	view, err := NewGraphViewWithFacts(base, facts)
	if err != nil {
		t.Fatal(err)
	}
	edges, err := view.ContextReader().GetOutEdgesContext(ctx, "b")
	if err != nil || len(edges) != 1 || edges[0].To != "c" {
		t.Fatalf("overlay outgoing = %#v, %v", edges, err)
	}
	if edges[0].Meta[basetypes.MetaFactOrigin] != FactOriginEnriched || edges[0].Meta[basetypes.MetaAnalysisRevision] != "r2" {
		t.Fatalf("overlay metadata = %#v", edges[0].Meta)
	}
	node, err := view.ContextReader().GetNodeContext(ctx, "c")
	if err != nil || node == nil {
		t.Fatalf("overlay node = %#v, %v", node, err)
	}
	baseEdges, err := graph_store.ReadAllEdgesStrict(ctx, base)
	if err != nil || len(baseEdges) != 1 {
		t.Fatalf("base edges mutated = %#v, %v", baseEdges, err)
	}
}

func TestGraphViewFactsOverlayScopesGapCodesToCandidateSet(t *testing.T) {
	for _, tc := range []struct {
		name         string
		candidateKey string
		wantGap      bool
	}{
		{name: "candidate scoped", candidateKey: "candidate-set"},
		{name: "query scoped", wantGap: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := graph_memory.New()
			view, err := NewGraphViewWithFacts(base, EnrichedFactSet{
				CandidateKey: tc.candidateKey,
				GapCodes:     []string{basetypes.GapValueDefinitionMissing},
			})
			if err != nil {
				t.Fatal(err)
			}
			gotGap := false
			for _, code := range view.gapCodes {
				if code == basetypes.GapValueDefinitionMissing {
					gotGap = true
				}
			}
			if gotGap != tc.wantGap {
				t.Fatalf("query-wide gaps = %v, want gap=%v", view.gapCodes, tc.wantGap)
			}
		})
	}
}

func TestGraphViewFactsOverlayBaseWinsOnLogicalConflict(t *testing.T) {
	ctx := context.Background()
	base := graph_memory.New()
	for _, node := range []*basetypes.Node{{ID: "a"}, {ID: "b"}} {
		if err := base.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	baseEdge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 8, SourceCol: 2, Origin: basetypes.OriginASTResolved}
	if err := base.AddEdgeContext(ctx, baseEdge); err != nil {
		t.Fatal(err)
	}
	view, err := NewGraphViewWithFacts(base, EnrichedFactSet{Edges: []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 8, SourceCol: 2, Origin: basetypes.OriginSpeculative}}})
	if err != nil {
		t.Fatal(err)
	}
	edges, err := view.ContextReader().GetOutEdgesContext(ctx, "a")
	if err != nil || len(edges) != 1 || edges[0].Origin != basetypes.OriginASTResolved {
		t.Fatalf("base conflict winner = %#v, %v", edges, err)
	}
}

func TestGraphViewFactsOverlaySeparatesCallSiteBindings(t *testing.T) {
	ctx := context.Background()
	base := graph_memory.New()
	for _, node := range []*basetypes.Node{{ID: "value"}, {ID: "sink"}} {
		if err := base.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	facts := EnrichedFactSet{Edges: []*basetypes.Edge{
		{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10, SourceCol: 4, Meta: map[string]any{basetypes.MetaCallSiteID: "call-1", basetypes.MetaArgIndex: 1}},
		{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10, SourceCol: 4, Meta: map[string]any{basetypes.MetaCallSiteID: "call-2", basetypes.MetaArgIndex: 2}},
	}}
	view, err := NewGraphViewWithFacts(base, facts)
	if err != nil {
		t.Fatal(err)
	}
	edges, err := view.ContextReader().GetOutEdgesContext(ctx, "value")
	if err != nil || len(edges) != 2 {
		t.Fatalf("call-site overlay edges = %#v, %v", edges, err)
	}
}

func TestGraphViewFactsOverlayBaseWinsAgainstEnrichedBinding(t *testing.T) {
	ctx := context.Background()
	base := graph_memory.New()
	for _, node := range []*basetypes.Node{{ID: "value"}, {ID: "sink"}} {
		if err := base.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	if err := base.AddEdgeContext(ctx, &basetypes.Edge{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10, SourceCol: 4}); err != nil {
		t.Fatal(err)
	}
	view, err := NewGraphViewWithFacts(base, EnrichedFactSet{Edges: []*basetypes.Edge{{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10, SourceCol: 4, Meta: map[string]any{basetypes.MetaCallSiteID: "call-1", basetypes.MetaArgIndex: 1}}}})
	if err != nil {
		t.Fatal(err)
	}
	edges, err := view.ContextReader().GetOutEdgesContext(ctx, "value")
	if err != nil || len(edges) != 1 || edges[0].Meta[basetypes.MetaCallSiteID] != nil {
		t.Fatalf("base edge was not retained as sole winner: %#v, %v", edges, err)
	}
}

func TestGraphViewFactsOverlayMemorySQLiteParity(t *testing.T) {
	ctx := context.Background()
	nodes := []*basetypes.Node{{ID: "a"}, {ID: "b"}}
	edges := []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved}}
	memory := graph_memory.New()
	if err := memory.AddBatchContext(ctx, nodes, edges); err != nil {
		t.Fatal(err)
	}
	sqlite, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "overlay.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlite.Close() })
	if err := sqlite.AddBatchContext(ctx, nodes, edges); err != nil {
		t.Fatal(err)
	}
	facts := EnrichedFactSet{Revision: "r1", Nodes: []*basetypes.Node{{ID: "c"}}, Edges: []*basetypes.Edge{{From: "b", To: "c", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTInferred}}}
	memoryView, err := NewGraphViewWithFacts(memory, facts)
	if err != nil {
		t.Fatal(err)
	}
	sqliteView, err := NewGraphViewWithFacts(sqlite, facts)
	if err != nil {
		t.Fatal(err)
	}
	memoryEdges, err := memoryView.ContextReader().GetOutEdgesContext(ctx, "b")
	if err != nil {
		t.Fatal(err)
	}
	sqliteEdges, err := sqliteView.ContextReader().GetOutEdgesContext(ctx, "b")
	if err != nil {
		t.Fatal(err)
	}
	if len(memoryEdges) != 1 || len(sqliteEdges) != 1 || overlayEdgeKey(memoryEdges[0]) != overlayEdgeKey(sqliteEdges[0]) || memoryEdges[0].Meta[basetypes.MetaAnalysisRevision] != sqliteEdges[0].Meta[basetypes.MetaAnalysisRevision] {
		t.Fatalf("overlay parity memory=%#v sqlite=%#v", memoryEdges, sqliteEdges)
	}
	memoryIncoming, err := memoryView.ContextReader().GetInEdgesContext(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	sqliteIncoming, err := sqliteView.ContextReader().GetInEdgesContext(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	if len(memoryIncoming) != 1 || len(sqliteIncoming) != 1 || overlayEdgeKey(memoryIncoming[0]) != overlayEdgeKey(sqliteIncoming[0]) {
		t.Fatalf("overlay reverse parity memory=%#v sqlite=%#v", memoryIncoming, sqliteIncoming)
	}
}

func TestGraphViewFactsOverlayPreservesFullReaderContract(t *testing.T) {
	ctx := context.Background()
	base := graph_memory.New()
	if err := base.AddNodeContext(ctx, &basetypes.Node{ID: "base", Name: "base"}); err != nil {
		t.Fatal(err)
	}
	view, err := NewGraphViewWithFacts(base, EnrichedFactSet{Nodes: []*basetypes.Node{{ID: "overlay", Name: "overlay"}}})
	if err != nil {
		t.Fatal(err)
	}
	reader, ok := view.ContextReader().(graph_store.ContextReader)
	if !ok {
		t.Fatal("facts overlay did not preserve ContextReader")
	}
	node, err := reader.GetNodeContext(ctx, "overlay")
	if err != nil || node == nil {
		t.Fatalf("overlay full-reader node = %#v, %v", node, err)
	}
	if count, err := reader.NodeCountContext(ctx); err != nil || count != 2 {
		t.Fatalf("overlay node count = %d, %v", count, err)
	}
}
