package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestPythonLambdaConfigReadSurvivesIndexing checks persisted callable ownership.
func TestPythonLambdaConfigReadSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	closureID, keyID := "", ""
	websocketEvents := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "LambdaConfig.py" {
			continue
		}
		if node.Kind == basetypes.KindClosure {
			closureID = node.ID
		}
		if node.Kind == basetypes.KindConfigKey && node.Name == "TOKEN" {
			keyID = node.ID
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaEventKind] == basetypes.EventKindWebSocket {
			websocketEvents[node.Name] = node.ID
		}
	}
	if closureID == "" || keyID == "" || len(websocketEvents) != 2 {
		t.Fatalf("indexed closure=%q config key=%q websocket events=%v", closureID, keyID, websocketEvents)
	}
	owned := map[string]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "LambdaConfig.py" && edge.Kind == basetypes.EdgeReadsConfig && edge.To == keyID {
			if edge.From != closureID || edge.SourceCol <= 0 {
				t.Fatalf("indexed config edge=%#v, want closure owner and source column", edge)
			}
			owned["TOKEN"] = true
		}
		if filepath.Base(edge.SourceFile) == "LambdaConfig.py" && edge.Kind == basetypes.EdgeEmits {
			for path, eventID := range websocketEvents {
				if edge.To == eventID {
					if edge.From != closureID || edge.SourceCol <= 0 {
						t.Fatalf("indexed websocket edge=%#v, want closure owner and source column", edge)
					}
					owned[path] = true
				}
			}
		}
	}
	if !owned["TOKEN"] || !owned["/client"] || !owned["/upstream"] {
		t.Fatalf("indexed callable-owned facts=%v", owned)
	}
}
