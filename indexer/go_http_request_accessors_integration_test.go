package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestGoHTTPRequestAccessorsSurviveIndexing checks request accessor semantics require a typed request receiver.
func TestGoHTTPRequestAccessorsSurviveIndexing(t *testing.T) {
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
			seen := map[int]string{}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
				if filepath.Base(edge.SourceFile) != "HTTPRequestAccessors.go" || edge.Kind != basetypes.EdgeArgOf {
					continue
				}
				seen[edge.Line], _ = edge.Meta[basetypes.MetaSemanticCategory].(string)
			}
			if seen[11] != "" || seen[12] != "form_value" || seen[13] != "" || seen[14] != "path_value" {
				t.Fatalf("categories=%v", seen)
			}
		})
	}
}
