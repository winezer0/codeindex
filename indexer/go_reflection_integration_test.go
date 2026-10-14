package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoReflectionIdentifierKeySurvivesIndexing verifies symbolic reflection evidence through Phase 3.
func TestGoReflectionIdentifierKeySurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "Reflection.go" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if edge.Meta[basetypes.MetaDynamicMechanism] != string(basetypes.DynamicMechanismReflection) {
			continue
		}
		if edge.Meta[basetypes.MetaDynKey] != "method" || edge.Meta[basetypes.MetaDynamicKeyKind] != string(basetypes.DynamicKeyConstant) || !basetypes.IsUnresolvedTarget(edge.To) {
			t.Fatalf("indexed reflection edge=%#v", edge)
		}
		return
	}
	t.Fatal("missing symbolic reflection call")
}
