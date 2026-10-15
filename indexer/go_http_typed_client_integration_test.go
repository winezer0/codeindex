package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestGoTypedHTTPClientSemanticsSurviveIndexing checks typed HTTP client calls retain semantic evidence.
func TestGoTypedHTTPClientSemanticsSurviveIndexing(t *testing.T) {
	fullOnly := pipeline.FullValueFlowOptions()
	fullOnly.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	for _, mode := range []struct {
		name    string
		options pipeline.ExtractOptions
	}{{"default", pipeline.DefaultExtractOptions()}, {"full_only", fullOnly}} {
		t.Run(mode.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = mode.options
			graph, _, _ := IndexVulnDemoFixture(t, "go-flow", cfg)
			seen := map[int]bool{}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
				if filepath.Base(edge.SourceFile) != "HTTPClientTyped.go" || edge.Kind != basetypes.EdgeArgOf {
					continue
				}
				seen[edge.Line] = true
				if category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string); category != "http_client" {
					t.Errorf("line %d category=%q", edge.Line, category)
				}
			}
			if !seen[6] || !seen[7] || !seen[8] {
				t.Fatalf("arguments=%v", seen)
			}
		})
	}
}
