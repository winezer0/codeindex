package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCppAliasReceiverFieldSurvivesIndexing checks the resolved alias chain.
func TestCppAliasReceiverFieldSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	owners := map[string]string{}
	fields := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "Alias.cpp" {
			continue
		}
		if node.Kind == basetypes.KindFunction {
			owners[node.ID] = node.Name
		}
		if node.Kind == basetypes.KindField && node.Name == "value" {
			receiver, _ := node.Meta[basetypes.MetaReceiver].(string)
			fields[receiver] = node.ID
		}
	}
	reads := map[string]string{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "Alias.cpp" && edge.Kind == basetypes.EdgeReads {
			reads[owners[edge.From]] = edge.To
		}
	}
	if fields["AliasBox"] == "" || fields["RightBox"] == "" || reads["aliasRead"] != fields["AliasBox"] || reads["localFirst"] != fields["AliasBox"] || reads["localSecond"] != fields["RightBox"] {
		t.Fatalf("fields=%v reads=%v", fields, reads)
	}
}
