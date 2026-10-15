package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustTraitDefaultMethodSurvivesIndexing checks method ownership and parameters.
func TestRustTraitDefaultMethodSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	traitID, methodID, paramID, genericID := "", "", "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "TraitDefault.rs" {
			continue
		}
		switch {
		case node.Kind == basetypes.KindInterface && node.Name == "Runner":
			traitID = node.ID
		case node.Kind == basetypes.KindMethod && node.Name == "run":
			methodID = node.ID
		case node.Kind == basetypes.KindParam && node.Name == "value":
			paramID = node.ID
		case node.Kind == basetypes.KindGenericParam && node.Name == "U":
			genericID = node.ID
		case node.Kind == basetypes.KindFunction && node.Name == "run":
			t.Error("trait method persisted as a free function")
		}
	}
	if traitID == "" || methodID == "" || paramID == "" || genericID == "" {
		t.Fatalf("trait=%q method=%q parameter=%q generic=%q", traitID, methodID, paramID, genericID)
	}
	member, param, generic, returned := false, false, false, false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "TraitDefault.rs" {
			continue
		}
		if edge.Kind == basetypes.EdgeMemberOf && edge.From == methodID && edge.To == traitID {
			member = true
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.From == paramID && edge.To == methodID {
			param = true
		}
		if edge.Kind == basetypes.EdgeMemberOf && edge.From == genericID && edge.To == methodID {
			generic = true
		}
		if edge.Kind == basetypes.EdgeValueFlow && edge.From == paramID && edge.To == methodID {
			returned = true
		}
	}
	if !member || !param || !generic || !returned {
		t.Fatalf("member_of=%v param_of=%v generic=%v return_flow=%v", member, param, generic, returned)
	}
}
