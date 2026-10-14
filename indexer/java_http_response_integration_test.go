package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexJavaResponseCategoryRequiresReceiver checks persisted HTTP semantics.
func TestIndexJavaResponseCategoryRequiresReceiver(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-http-response", DefaultConfig())
	seenOrdinary := false
	seenResponse := false
	seenShadow := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil {
			continue
		}
		category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string)
		if edge.Line == 6 && edge.Kind == basetypes.EdgeReturnsTo {
			seenOrdinary = true
			if category != "" {
				t.Errorf("ordinary status response category=%q, want empty", category)
			}
		}
		if edge.Line == 7 && edge.Kind == basetypes.EdgeArgOf {
			seenResponse = true
			if category != "response_encode" {
				t.Errorf("ResponseEntity argument category=%q, want response_encode", category)
			}
		}
		if edge.Line == 9 && edge.Kind == basetypes.EdgeArgOf {
			seenShadow = true
			if category != "" {
				t.Errorf("shadowed ResponseEntity category=%q, want empty", category)
			}
		}
	}
	if !seenOrdinary || !seenResponse || !seenShadow {
		t.Errorf("missing indexed facts: ordinary=%t response=%t shadow=%t", seenOrdinary, seenResponse, seenShadow)
	}
}
