package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptBareArrowParameterPersists checks parameter and argument identity.
func TestTypeScriptBareArrowParameterPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var callableID, parameterID, passthroughID, passthroughParamID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "BareArrow.ts") {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "identity" {
			callableID = node.ID
			if node.ArgCount == nil || !node.ArgCount.Contains(1) || node.ArgCount.Contains(0) {
				t.Fatalf("indexed bare arrow arity=%#v", node.ArgCount)
			}
		}
		if node.Kind == basetypes.KindParam && node.Name == "item" {
			parameterID = node.ID
			if node.Meta[basetypes.MetaPosition] != 1 {
				t.Fatalf("indexed bare arrow parameter position=%v", node.Meta[basetypes.MetaPosition])
			}
		}
		if node.Kind == basetypes.KindFunction && node.Name == "passthrough" {
			passthroughID = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "value" && node.StartLine == 3 {
			passthroughParamID = node.ID
		}
	}
	if callableID == "" || parameterID == "" {
		t.Fatalf("missing indexed bare arrow facts: function=%q parameter=%q", callableID, parameterID)
	}
	paramOf, argOf, implicitReturn := false, false, false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || !strings.HasSuffix(edge.SourceFile, "BareArrow.ts") {
			continue
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.From == parameterID && edge.To == callableID {
			paramOf = true
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.From == parameterID && basetypes.ToNodeFromID(edge.To).Name == "sink" && edge.Line == 1 {
			argOf = true
		}
		if edge.Kind == basetypes.EdgeValueFlow && edge.From == passthroughParamID && edge.To == passthroughID && edge.Line == 3 {
			implicitReturn = true
		}
	}
	if !paramOf || !argOf || !implicitReturn {
		t.Fatalf("indexed bare arrow edges: param_of=%v arg_of=%v implicit_return=%v", paramOf, argOf, implicitReturn)
	}
}
