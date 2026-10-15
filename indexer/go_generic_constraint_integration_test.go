package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoGenericConstraintSkipsSelfReference checks generic self references do not persist as type targets.
func TestGoGenericConstraintSkipsSelfReference(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	functionID := ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "GenericConstraint.go" && node.Kind == basetypes.KindFunction && node.Name == "constrained" {
			functionID = node.ID
			break
		}
	}
	if functionID == "" {
		t.Fatal("missing constrained function")
	}
	paramID := ""
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeMemberOf && edge.To == functionID {
			paramID = edge.From
			break
		}
	}
	if paramID == "" {
		t.Fatal("missing constrained generic parameter")
	}
	targets := map[string]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeTypedAs && edge.From == paramID {
			targets[basetypes.ToNodeFromID(edge.To).Name] = true
		}
	}
	if !targets["GenericConstraint"] || targets["T"] {
		t.Fatalf("indexed generic constraint targets = %v", targets)
	}
}
