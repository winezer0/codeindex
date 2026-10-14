package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptReadonlyOptionalParameterPropertyPersists checks indexed field facts.
func TestTypeScriptReadonlyOptionalParameterPropertyPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[string]string{"service": "Service", "token": "string"}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "NestConstructor.ts") || node.Kind != basetypes.KindField || node.Meta[basetypes.MetaReceiver] != "Controller" {
			continue
		}
		if expected, ok := want[node.Name]; ok {
			if node.Meta[basetypes.MetaFieldType] != expected {
				t.Fatalf("%s type=%v, want %s", node.Name, node.Meta[basetypes.MetaFieldType], expected)
			}
			delete(want, node.Name)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing indexed parameter properties: %v", want)
	}
}
