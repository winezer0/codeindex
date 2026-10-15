package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoORMTableNameOverrideSurvivesIndexing checks GORM TableName evidence survives Phase 1–3.
func TestGoORMTableNameOverrideSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	tableID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "ORMOverride.go" && node.Kind == basetypes.KindTable && node.Name == "custom_users" {
			tableID = node.ID
			break
		}
	}
	if tableID == "" {
		t.Fatal("missing overridden custom_users table")
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeModelsTable || edge.To != tableID {
			continue
		}
		if tableName, ok := edge.Meta[basetypes.MetaTableName].(string); !ok || tableName != "custom_users" {
			t.Fatalf("models_table table_name = %v, want custom_users", edge.Meta[basetypes.MetaTableName])
		}
		if derivation, ok := edge.Meta[basetypes.MetaDerivation].(string); !ok || derivation != "override" {
			t.Fatalf("models_table derivation = %v, want override", edge.Meta[basetypes.MetaDerivation])
		}
		return
	}
	t.Fatal("missing models_table edge for custom_users")
}
