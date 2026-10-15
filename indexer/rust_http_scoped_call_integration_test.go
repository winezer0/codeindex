package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestRustScopedHTTPCallSurvivesIndexing checks call argument categories.
func TestRustScopedHTTPCallSurvivesIndexing(t *testing.T) {
	fullOnly := pipeline.FullValueFlowOptions()
	fullOnly.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	for _, mode := range []struct {
		name    string
		options pipeline.ExtractOptions
	}{
		{"default", pipeline.DefaultExtractOptions()},
		{"full_only", fullOnly},
	} {
		t.Run(mode.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = mode.options
			graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
			seen := map[int]bool{}
			for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
				if filepath.Base(edge.SourceFile) != "HttpCall.rs" || edge.Kind != basetypes.EdgeArgOf {
					continue
				}
				category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string)
				switch edge.Line {
				case 2:
					seen[2] = true
					if category != "http_client" {
						t.Errorf("reqwest category=%q", category)
					}
				case 3:
					seen[3] = true
					if category != "" {
						t.Errorf("fake category=%q", category)
					}
				case 4, 5, 6, 7:
					seen[edge.Line] = true
					if category != "" {
						t.Errorf("fake receiver line %d category=%q", edge.Line, category)
					}
				}
			}
			if !seen[2] || !seen[3] || !seen[4] || !seen[5] || !seen[6] || !seen[7] {
				t.Fatalf("arguments=%v", seen)
			}
		})
	}
}
