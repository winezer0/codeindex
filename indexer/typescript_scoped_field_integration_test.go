package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptSameNameClassReadsPersistExactFields checks indexed read targets.
func TestTypeScriptSameNameClassReadsPersistExactFields(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	fields := map[int]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindField && node.Name == "value" && strings.HasSuffix(node.FilePath, "ScopedFields.ts") {
			fields[node.StartLine] = node.ID
		}
	}
	if len(fields) != 2 {
		t.Fatalf("field declarations=%v", fields)
	}
	want := map[int]string{4: fields[3], 10: fields[9]}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReads || !strings.HasSuffix(edge.SourceFile, "ScopedFields.ts") || want[edge.Line] == "" {
			continue
		}
		if edge.To != want[edge.Line] {
			t.Fatalf("line %d reads %s, want %s", edge.Line, edge.To, want[edge.Line])
		}
		delete(want, edge.Line)
	}
	if len(want) != 0 {
		t.Fatalf("missing exact indexed reads: %v", want)
	}
}
