package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptScopedVariableFieldsPersistExactTargets checks local classes in Phase 1-3.
func TestTypeScriptScopedVariableFieldsPersistExactTargets(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	fields := map[int]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindField && node.Name == "value" && strings.HasSuffix(node.FilePath, "ScopedVariables.ts") {
			fields[node.StartLine] = node.ID
		}
	}
	if len(fields) != 2 {
		t.Fatalf("fields=%v", fields)
	}
	want := map[basetypes.EdgeKind]map[int]string{
		basetypes.EdgeWrites: {4: fields[2], 10: fields[8]},
		basetypes.EdgeReads:  {5: fields[2], 11: fields[8]},
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || !strings.HasSuffix(edge.SourceFile, "ScopedVariables.ts") {
			continue
		}
		if target := want[edge.Kind][edge.Line]; target != "" {
			if edge.To != target {
				t.Fatalf("%s line %d target=%s, want %s", edge.Kind, edge.Line, edge.To, target)
			}
			delete(want[edge.Kind], edge.Line)
		}
	}
	for kind, missing := range want {
		if len(missing) != 0 {
			t.Errorf("missing %s targets: %v", kind, missing)
		}
	}
}
