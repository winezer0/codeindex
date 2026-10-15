package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptPlainDecoratorFactsPersist checks class and method annotations.
func TestTypeScriptPlainDecoratorFactsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[string]string{"Box": "sealed", "run": "logged"}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeAnnotated || !strings.HasSuffix(edge.SourceFile, "PlainDecorators.ts") {
			continue
		}
		owner := basetypes.ToNodeFromID(edge.From).Name
		if target, ok := want[owner]; ok && basetypes.ToNodeFromID(edge.To).Name == target {
			delete(want, owner)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing persisted decorators: %v", want)
	}
}
