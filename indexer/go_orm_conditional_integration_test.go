package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoConditionalORMTableNameStaysConventional checks divergent TableName returns do not persist an override.
func TestGoConditionalORMTableNameStaysConventional(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "ORMConditional.go" || node.Kind != basetypes.KindTable {
			continue
		}
		if node.Name != "orm_conditional_users" {
			continue
		}
		if derivation, ok := node.Meta[basetypes.MetaDerivation].(string); !ok || derivation != "tag" {
			t.Fatalf("table derivation = %v, want tag", node.Meta[basetypes.MetaDerivation])
		}
		return
	}
	t.Fatal("missing conventional ORMConditionalUser table")
}
