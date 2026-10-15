package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestTypeScriptRenderAndFullOnlyArgumentPersist checks Phase 1–3 TSX facts.
func TestTypeScriptRenderAndFullOnlyArgumentPersist(t *testing.T) {
	cfg := DefaultConfig()
	options := pipeline.FullValueFlowOptions()
	options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	cfg.ParserOptions = options
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", cfg)
	var inputID, valueID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindParam {
			continue
		}
		if node.Name == "input" && node.StartLine == 3 {
			inputID = node.ID
		}
		if node.Name == "value" && node.StartLine == 1 {
			valueID = node.ID
		}
	}
	if inputID == "" || valueID == "" {
		t.Fatalf("missing parameter endpoints: input=%q value=%q", inputID, valueID)
	}
	var render, argument bool
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil {
			continue
		}
		if edge.Kind == basetypes.EdgeRendersChild && basetypes.ToNodeFromID(edge.From).Name == "Page" {
			name := basetypes.ToNodeFromID(edge.To).Name
			if name == "Badge" {
				t.Fatal("Page borrowed nested Badge render")
			}
			if name == "Header" && edge.Line == 6 {
				render = true
			}
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Line == 5 && edge.From == inputID && edge.To == valueID && edge.Meta[basetypes.MetaArgIndex] == 1 {
			argument = true
		}
	}
	if !render || !argument {
		t.Fatalf("render=%v argument=%v", render, argument)
	}
}

// TestTypeScriptFullOnlyCallResultsPersist checks direct and nested result targets.
func TestTypeScriptFullOnlyCallResultsPersist(t *testing.T) {
	cfg := DefaultConfig()
	opts := pipeline.FullValueFlowOptions()
	opts.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	cfg.ParserOptions = opts
	graph, _, result := IndexVulnDemoFixture(t, "typescript-render-flow", cfg)
	want := map[string]bool{"direct": false, "alias": false}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || !strings.HasSuffix(edge.SourceFile, "ResultFlow.ts") {
			continue
		}
		name := basetypes.ToNodeFromID(edge.To).Name
		if _, ok := want[name]; !ok {
			continue
		}
		if basetypes.ToNodeFromID(edge.From).Name != "source" {
			t.Fatalf("result edge source=%s, want source", edge.From)
		}
		if want[name] {
			t.Fatalf("duplicate result edge to %s", name)
		}
		want[name] = true
	}
	for name, found := range want {
		if !found {
			t.Errorf("missing persisted call result to %s; unresolved=%v", name, result.UnresolvedDataflowEvidence)
		}
	}
}
