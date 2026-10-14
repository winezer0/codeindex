package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpReflectionNameofSurvivesIndexing checks constant dynamic call evidence after Phase 3.
func TestCSharpReflectionNameofSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "Reflection.cs" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if edge.Meta[basetypes.MetaDynamicMechanism] != string(basetypes.DynamicMechanismReflection) {
			continue
		}
		if edge.Meta[basetypes.MetaDynKey] != "Run" || edge.Meta[basetypes.MetaDynamicKeyKind] != string(basetypes.DynamicKeyConstant) || !basetypes.IsUnresolvedTarget(edge.To) {
			t.Fatalf("indexed reflection edge=%#v", edge)
		}
		return
	}
	t.Fatal("missing indexed nameof reflection call")
}
