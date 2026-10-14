package indexer_test

import (
	"path/filepath"
	"reflect"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCppQualifiedFriendSurvivesIndexing checks persisted access evidence.
func TestCppQualifiedFriendSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "SameLine.cpp" && node.Kind == basetypes.KindType && node.Name == "Vault" {
			friends, _ := node.Meta[basetypes.MetaFriendOwners].([]string)
			if !reflect.DeepEqual(friends, []string{"ns::Trusted"}) {
				t.Fatalf("indexed friend owners=%#v", node.Meta[basetypes.MetaFriendOwners])
			}
			return
		}
	}
	t.Fatal("missing Vault")
}
