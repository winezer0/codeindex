package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestCSharpHTTPReceiverEvidenceSurvivesIndexing checks semantic categories after indexing.
func TestCSharpHTTPReceiverEvidenceSurvivesIndexing(t *testing.T) {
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
			graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", cfg)
			seen := map[int]bool{}
			for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
				if edge == nil || filepath.Base(edge.SourceFile) != "HttpReceiver.cs" || edge.Kind != basetypes.EdgeArgOf {
					continue
				}
				category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string)
				switch edge.Line {
				case 4:
					seen[4] = true
					if category == "http_client" {
						t.Errorf("Fake.GetAsync indexed as HTTP: %+v", edge)
					}
				case 5:
					seen[5] = true
					if category != "http_client" {
						t.Errorf("HttpClient.GetAsync category=%q", category)
					}
				case 11, 12:
					seen[edge.Line] = true
					if category != "" {
						t.Errorf("fake query line %d category=%q", edge.Line, category)
					}
				case 13:
					seen[13] = true
					if category != "query_get" {
						t.Errorf("request query category=%q", category)
					}
				case 19, 20:
					seen[edge.Line] = true
					if category != "" {
						t.Errorf("fake response line %d category=%q", edge.Line, category)
					}
				case 21, 22:
					seen[edge.Line] = true
					if category != "response_encode" {
						t.Errorf("real response line %d category=%q", edge.Line, category)
					}
				case 27, 28:
					seen[edge.Line] = true
					if category != "" {
						t.Errorf("fake binder line %d category=%q", edge.Line, category)
					}
				case 29:
					seen[29] = true
					if category != "request_binding" {
						t.Errorf("ModelBinder category=%q", category)
					}
				case 31:
					seen[31] = true
					if category != "" {
						t.Errorf("plain Ok category=%q", category)
					}
				case 32:
					seen[32] = true
					if category != "response_encode" {
						t.Errorf("controller Ok category=%q", category)
					}
				}
			}
			if !seen[4] || !seen[5] || !seen[11] || !seen[12] || !seen[13] || !seen[19] || !seen[20] || !seen[21] || !seen[22] || !seen[27] || !seen[28] || !seen[29] || !seen[31] || !seen[32] {
				t.Fatalf("missing arguments: %v", seen)
			}
		})
	}
}
