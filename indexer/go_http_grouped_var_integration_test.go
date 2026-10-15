package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoHTTPGroupedVarShadowSurvivesIndexing checks grouped var bindings do not persist HTTP client semantics.
func TestGoHTTPGroupedVarShadowSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "HTTPGroupedVar.go" || edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		if category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string); category != "" {
			t.Fatalf("grouped var HTTP semantics=%#v", edge.Meta)
		}
		return
	}
	t.Fatal("missing indexed grouped var call argument")
}
