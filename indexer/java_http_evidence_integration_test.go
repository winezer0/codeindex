package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestIndexJavaHTTPCallRequiresTypeEvidence checks persisted semantic categories.
func TestIndexJavaHTTPCallRequiresTypeEvidence(t *testing.T) {
	fullOnly := pipeline.FullValueFlowOptions()
	fullOnly.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	for _, mode := range []struct {
		name    string
		options pipeline.ExtractOptions
	}{
		{name: "default", options: pipeline.DefaultExtractOptions()},
		{name: "full_only", options: fullOnly},
	} {
		t.Run(mode.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = mode.options
			graph, _, _ := IndexVulnDemoFixture(t, "java-http-evidence", cfg)
			owner := requireTruthNode(t, graph, truthNode{fileSuffix: "Handler.java", name: "run", kind: basetypes.KindMethod, typeName: "Handler"})
			expected := map[int]string{8: "query_get", 9: "", 10: "http_client", 11: ""}
			seen := map[int]bool{}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
				if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.Meta[basetypes.MetaArgIndex] != 1 {
					continue
				}
				want, ok := expected[edge.Line]
				if !ok {
					continue
				}
				category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string)
				if edge.SourceFile != "Handler.java" || edge.SourceCol < 1 || edge.Meta[basetypes.MetaCallerCallable] != owner.ID || category != want {
					t.Errorf("line %d indexed HTTP evidence: %#v, want category %q and owner %q", edge.Line, edge, want, owner.ID)
				}
				seen[edge.Line] = true
			}
			for line := range expected {
				if !seen[line] {
					t.Errorf("missing argument at line %d", line)
				}
			}
		})
	}
}
