package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoConfigReceiverBindingSurvivesIndexing checks Viper import aliases do not classify unrelated methods.
func TestGoConfigReceiverBindingSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	keys := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "ConfigViperReceiver.go" && node.Kind == basetypes.KindConfigKey {
			keys[node.Name] = true
		}
	}
	if !keys["real.key"] || !keys["PORT"] || keys["not.config"] {
		t.Fatalf("indexed configuration keys=%v", keys)
	}
}
