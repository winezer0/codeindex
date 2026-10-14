package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestKotlinAnonymousFunctionOwnersSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "kotlin-contracts", DefaultConfig())
	closures := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "AnonymousFunction.kt" && node.Kind == basetypes.KindClosure {
			closures[node.ID] = true
		}
	}
	if len(closures) != 2 {
		t.Fatalf("indexed anonymous functions=%v, want two", closures)
	}
	owners := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "AnonymousFunction.kt" || edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Name != "sink" {
			continue
		}
		if !closures[edge.From] {
			t.Errorf("sink call owner=%q is not an indexed anonymous function", edge.From)
		}
		owners[edge.From] = true
	}
	if len(owners) != 2 {
		t.Fatalf("indexed sink call owners=%v, want both anonymous functions", owners)
	}
}
