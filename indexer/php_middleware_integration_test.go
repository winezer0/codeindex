package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestPHPMiddlewareActionFilterPersists checks static and dynamic filters after indexing.
func TestPHPMiddlewareActionFilterPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-laravel-middleware", DefaultConfig())
	staticIndex := requireTruthNode(t, graph, truthNode{fileSuffix: "Controllers.php", name: "index", kind: basetypes.KindMethod, typeName: "StaticController"})
	seen := 0
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Meta[basetypes.MetaDispatchMacro] != "middleware" {
			continue
		}
		seen++
		target := basetypes.ToNodeFromID(edge.To)
		if edge.Kind != basetypes.EdgeCalls || edge.From != staticIndex.ID || edge.Line != 8 || edge.SourceCol == 0 || target.Name != "handle" || target.TypeName != "AuthMiddleware" {
			t.Errorf("unexpected middleware fact: edge=%#v target=%#v", edge, target)
		}
	}
	if seen != 1 {
		t.Errorf("middleware facts=%d, want 1", seen)
	}
}
