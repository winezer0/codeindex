package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCppOwnerEvidenceSurvivesIndexing checks nested ownership and visibility in persisted facts.
func TestCppOwnerEvidenceSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	seen := map[string]int{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "OwnerContracts.cpp" {
			continue
		}
		if node.Kind == basetypes.KindMethod {
			seen[node.Name]++
			if node.Meta[basetypes.MetaReceiver] != "OuterContract::InnerContract" {
				t.Errorf("method=%s owner=%v", node.Name, node.Meta[basetypes.MetaReceiver])
			}
		}
		if node.Name == "hiddenContract" && node.Meta[basetypes.MetaVisibility] != basetypes.VisibilityPrivate {
			t.Errorf("hidden visibility=%v", node.Meta)
		}
		if node.Name == "protectedContract" && node.Meta[basetypes.MetaVisibility] != basetypes.VisibilityProtected {
			t.Errorf("field visibility=%v", node.Meta)
		}
	}
	for _, name := range []string{"InnerContract", "~InnerContract", "runContract"} {
		if seen[name] != 1 {
			t.Errorf("method %s count=%d", name, seen[name])
		}
	}
}
