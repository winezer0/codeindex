package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestRustResponseCategoryRequiresFrameworkEvidenceAfterIndexing checks facts.
func TestRustResponseCategoryRequiresFrameworkEvidenceAfterIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	seen := false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "HttpResponse.rs" || edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string)
		if edge.Line == 5 && category == "response_encode" {
			seen = true
		}
		if edge.Line >= 2 && edge.Line <= 4 && category == "response_encode" {
			t.Errorf("false response category: %+v", edge)
		}
	}
	if !seen {
		t.Fatal("missing scoped Actix response category")
	}
}
