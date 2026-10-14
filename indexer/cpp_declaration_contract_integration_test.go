package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCppDeclarationEvidenceSurvivesIndexing verifies Qt evidence and declaration slots after Phase 1-3.
func TestCppDeclarationEvidenceSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	seen := map[string]bool{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "DeclarationContracts.cpp" {
			continue
		}
		seen[node.Name] = true
		if node.Kind == basetypes.KindType {
			want := node.Name == "QtOwnMarker"
			if got := node.Meta[basetypes.MetaQtObject] == true; got != want {
				t.Errorf("Qt marker %s=%t", node.Name, got)
			}
		}
		if node.Kind == basetypes.KindParam {
			if node.Name != "value" || node.Meta[basetypes.MetaPosition] != 3 {
				t.Errorf("parameter=%s metadata=%v", node.Name, node.Meta)
			}
		}
	}
	for _, name := range []string{"QtCommentOnly", "QtStringOnly", "QtOwnMarker", "Pointer", "value"} {
		if !seen[name] {
			t.Errorf("missing %s", name)
		}
	}
}
