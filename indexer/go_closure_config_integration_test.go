package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoClosureConfigReadsSurviveIndexing checks distinct same-line owners.
func TestGoClosureConfigReadsSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	kinds := map[string]basetypes.NodeKind{}
	keys := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		kinds[node.ID] = node.Kind
		if node.Kind == basetypes.KindConfigKey {
			keys[node.ID] = node.Name
		}
	}
	readers := map[string]string{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "ConfigClosure.go" || edge.Kind != basetypes.EdgeReadsConfig {
			continue
		}
		if kinds[edge.From] != basetypes.KindClosure || edge.Line != 5 || edge.SourceCol <= 0 {
			t.Fatalf("invalid indexed closure read: %#v", edge)
		}
		readers[keys[edge.To]] = edge.From
	}
	if readers["FIRST"] == "" || readers["SECOND"] == "" || readers["FIRST"] == readers["SECOND"] {
		t.Fatalf("indexed readers=%v", readers)
	}
}
