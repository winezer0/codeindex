package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoGenericLocalTypesSurviveIndexing checks explicit generic local type evidence survives Phase 1–3.
func TestGoGenericLocalTypesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	locals := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "GenericLocals.go" && node.Kind == basetypes.KindLocal && (node.Name == "value" || node.Name == "pointer") {
			locals[node.Name] = node.ID
		}
	}
	if locals["value"] == "" || locals["pointer"] == "" {
		t.Fatalf("generic local nodes=%v", locals)
	}
	covered := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeTypedAs {
			continue
		}
		for name, id := range locals {
			if edge.From == id && basetypes.ToNodeFromID(edge.To).Name == "LocalBox" {
				covered[name] = true
			}
		}
	}
	if !covered["value"] || !covered["pointer"] {
		t.Fatalf("indexed generic typed_as=%v", covered)
	}
}
