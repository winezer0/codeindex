package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustAxumSameLineRouteOwnersSurviveIndexing checks persisted route owners.
func TestRustAxumSameLineRouteOwnersSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owners, routes := map[string]string{}, map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "AxumSameLine.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaFramework] == basetypes.FrameworkAxum {
			routes[node.Name] = node.ID
		}
	}
	if owners["first"] == "" || owners["second"] == "" || routes["/first"] == "" || routes["/second"] == "" {
		t.Fatalf("owners=%v routes=%v", owners, routes)
	}
	for route, owner := range map[string]string{"/first": "first", "/second": "second"} {
		seen := false
		for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
			if filepath.Base(edge.SourceFile) != "AxumSameLine.rs" || edge.Kind != basetypes.EdgeEmits || edge.To != routes[route] {
				continue
			}
			seen = true
			if edge.From != owners[owner] {
				t.Errorf("%s owner=%q, want %q", route, edge.From, owners[owner])
			}
		}
		if !seen {
			t.Errorf("missing %s emission", route)
		}
	}
}
