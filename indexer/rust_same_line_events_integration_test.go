package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustSameLineEventsSurviveIndexing checks event occurrence identity and owners.
func TestRustSameLineEventsSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owners := map[string]string{}
	events := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "EventSameLine.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindEvent && node.Name == "log.info" {
			if message, ok := node.Meta[basetypes.MetaMessage].(string); ok {
				events[message] = node.ID
			}
		}
	}
	if len(owners) != 2 || len(events) != 2 {
		t.Fatalf("indexed event owners=%v events=%v", owners, events)
	}
	owned := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "EventSameLine.rs" || edge.Kind != basetypes.EdgeEmits || edge.To != events["first"] && edge.To != events["second"] {
			continue
		}
		if edge.From == owners["first"] && edge.To == events["first"] {
			owned["first"] = true
		}
		if edge.From == owners["second"] && edge.To == events["second"] {
			owned["second"] = true
		}
	}
	if !owned["first"] || !owned["second"] {
		t.Fatalf("indexed tracing event owners=%v", owned)
	}
}
