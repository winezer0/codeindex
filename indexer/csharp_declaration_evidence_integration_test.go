package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpDeclarationEvidenceSurvivesIndexing checks call, parameter and framework facts after Phase 1-3.
func TestCSharpDeclarationEvidenceSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	ids := map[string]string{}
	wantSlots := map[string]int{"first": 1, "second": 2, "third": 3, "remaining": 4}
	route := false
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "DeclarationEvidence.cs" {
			continue
		}
		ids[node.Name] = node.ID
		if slot, ok := wantSlots[node.Name]; ok && node.Kind == basetypes.KindParam {
			if node.Meta[basetypes.MetaPosition] != slot {
				t.Errorf("parameter %s: %v", node.Name, node.Meta)
			}
			delete(wantSlots, node.Name)
		}
		if node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRoute {
			if node.Meta[basetypes.MetaPath] != "/evidence,a" || node.Meta[basetypes.MetaHTTPMethod] != "GET" {
				t.Errorf("false route: %v", node.Meta)
			}
			route = true
		}
	}
	if len(wantSlots) != 0 || !route {
		t.Fatalf("missing slots=%v route=%v", wantSlots, route)
	}
	for _, name := range []string{"RunEvidence", "Echo", "item", "input", "output"} {
		if ids[name] == "" {
			t.Fatalf("missing %s", name)
		}
	}
	seen := map[basetypes.EdgeKind]bool{}
	entity := false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "DeclarationEvidence.cs" {
			continue
		}
		if edge.Kind == basetypes.EdgeConsumes && edge.Meta[basetypes.MetaDbContext] == "EvidenceDatabase" {
			if edge.Meta[basetypes.MetaEntityType] != "EvidenceEntity" {
				t.Errorf("false entity: %v", edge.Meta)
			}
			entity = true
		}
		if edge.Line != 10 {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeCalls:
			if edge.From != ids["RunEvidence"] || edge.To != ids["Echo"] {
				t.Errorf("call=%+v", edge)
			}
			seen[edge.Kind] = true
		case basetypes.EdgeArgOf:
			if edge.From != ids["input"] || edge.To != ids["item"] {
				t.Errorf("argument=%+v", edge)
			}
			seen[edge.Kind] = true
		case basetypes.EdgeReturnsTo:
			if edge.From != ids["Echo"] || edge.To != ids["output"] {
				t.Errorf("return=%+v", edge)
			}
			seen[edge.Kind] = true
		}
	}
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo} {
		if !seen[kind] {
			t.Errorf("missing %s", kind)
		}
	}
	if !entity {
		t.Fatal("missing entity relationship")
	}
}
