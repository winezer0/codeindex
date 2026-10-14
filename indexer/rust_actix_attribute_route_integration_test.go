package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustActixAttributeRouteSurvivesIndexing checks static route identity.
func TestRustActixAttributeRouteSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	users, shared := "", ""
	routes := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "ActixRoute.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "users" {
			users = node.ID
		}
		if node.Kind == basetypes.KindFunction && node.Name == "shared" {
			shared = node.ID
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaFramework] == basetypes.FrameworkActix {
			routes[node.Name] = node.ID
		}
	}
	if users == "" || shared == "" || routes["/users"] == "" || routes["/read"] == "" || routes["/write"] == "" || len(routes) != 3 {
		t.Fatalf("users=%q shared=%q routes=%v", users, shared, routes)
	}
	seen := map[string]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeEmits {
			continue
		}
		for path, id := range routes {
			if edge.To != id {
				continue
			}
			seen[path] = true
			want := shared
			if path == "/users" {
				want = users
			}
			if edge.From != want {
				t.Errorf("%s route edge=%+v", path, edge)
			}
		}
	}
	if len(seen) != 3 {
		t.Fatalf("handler route edges=%v", seen)
	}
}
