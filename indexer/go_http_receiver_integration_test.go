package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestGoHTTPReceiverEvidenceSurvivesIndexing checks imported package evidence.
func TestGoHTTPReceiverEvidenceSurvivesIndexing(t *testing.T) {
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
			for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
				if edge == nil || filepath.Base(edge.SourceFile) != "HttpReceiver.go" || edge.Kind != basetypes.EdgeArgOf {
					continue
				}
				seen[edge.Line] = true
				category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string)
				switch edge.Line {
				case 10, 17, 22:
					if category != "" {
						t.Errorf("local receiver at line %d category=%q", edge.Line, category)
					}
				case 11, 15, 23:
					if category != "http_client" {
						t.Errorf("import receiver at line %d category=%q", edge.Line, category)
					}
				}
			}
			if !seen[10] || !seen[11] || !seen[15] || !seen[17] || !seen[22] || !seen[23] {
				t.Fatalf("arguments=%v", seen)
			}
		})
	}
}
