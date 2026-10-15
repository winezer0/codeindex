package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestJavaConfigSameLineMethodOwnersSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-same-line-flow", DefaultConfig())
	owners, keys := map[string]string{}, map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "ConfigSameLine.java" {
			continue
		}
		if node.Kind == basetypes.KindMethod && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindConfigKey {
			keys[node.Name] = node.ID
		}
	}
	got := map[string]string{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeReadsConfig && (edge.To == keys["FIRST"] || edge.To == keys["SECOND"]) {
			got[edge.To] = edge.From
		}
	}
	if owners["first"] == "" || owners["second"] == "" || got[keys["FIRST"]] != owners["first"] || got[keys["SECOND"]] != owners["second"] {
		t.Fatalf("persisted config owners=%v keys=%v methods=%v", got, keys, owners)
	}
}
