package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpConditionalAccessSurvivesIndexing checks nullable field reads after Phase 3.
func TestCSharpConditionalAccessSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner, field := "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "ConditionalAccess.cs" {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Read" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindField && node.Name == "Name" {
			field = node.ID
		}
	}
	if owner == "" || field == "" {
		t.Fatalf("owner=%q field=%q", owner, field)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "ConditionalAccess.cs" || edge.Kind != basetypes.EdgeReads || edge.From != owner || edge.Line != 7 {
			continue
		}
		if edge.To != field || edge.Meta[basetypes.MetaReceiverType] != "ConditionalProfile" {
			t.Fatalf("conditional read=%#v, want field=%q receiver=ConditionalProfile", edge, field)
		}
		return
	}
	t.Fatal("missing indexed conditional field read")
}
