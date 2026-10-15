package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestRustActixSameLineRouteOwnersSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owners, routes := map[string]string{}, map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "ActixSameLine.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaFramework] == basetypes.FrameworkActix {
			routes[node.Name] = node.ID
		}
	}
	for route, ownerName := range map[string]string{"/first-builder": "first", "/second-builder": "second"} {
		seen := false
		for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
			if filepath.Base(edge.SourceFile) != "ActixSameLine.rs" || edge.Kind != basetypes.EdgeEmits || edge.To != routes[route] {
				continue
			}
			seen = true
			if edge.From != owners[ownerName] {
				t.Errorf("%s owner=%q, want %q", route, edge.From, owners[ownerName])
			}
		}
		if owners[ownerName] == "" || routes[route] == "" || !seen {
			t.Errorf("missing persisted owner/route for %s: owners=%v routes=%v", route, owners, routes)
		}
	}
}
