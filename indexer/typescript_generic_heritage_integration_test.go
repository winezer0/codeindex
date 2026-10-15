package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptGenericHeritagePersistsOnlyDeclaredParents checks Phase 1-3 relations.
func TestTypeScriptGenericHeritagePersistsOnlyDeclaredParents(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	ids := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "GenericHeritage.ts") {
			continue
		}
		if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
			ids[node.Name] = node.ID
		}
	}
	for _, name := range []string{"Pair", "Marker", "Derived", "Impl"} {
		if ids[name] == "" {
			t.Fatalf("missing %s", name)
		}
	}
	want := map[string]bool{
		ids["Derived"] + ":" + ids["Pair"]:   false,
		ids["Derived"] + ":" + ids["Marker"]: false,
		ids["Impl"] + ":" + ids["Pair"]:      false,
		ids["Impl"] + ":" + ids["Marker"]:    false,
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || (edge.Kind != basetypes.EdgeExtends && edge.Kind != basetypes.EdgeImplements) {
			continue
		}
		if edge.From != ids["Derived"] && edge.From != ids["Impl"] {
			continue
		}
		key := edge.From + ":" + edge.To
		if _, ok := want[key]; !ok {
			t.Fatalf("unexpected generic heritage target: %+v", edge)
		}
		want[key] = true
	}
	for key, found := range want {
		if !found {
			t.Errorf("missing heritage edge %s", key)
		}
	}
}
