package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptCapturedReceiverRetainsBranchAmbiguity checks indexed closure facts.
func TestTypeScriptCapturedReceiverRetainsBranchAmbiguity(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var unresolvedCall, shadowField bool
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || !strings.HasSuffix(edge.SourceFile, "CapturedReceiver.ts") {
			continue
		}
		if edge.Line == 7 && edge.Kind == basetypes.EdgeCalls && edge.Meta[basetypes.MetaReceiver] == "item" {
			if !basetypes.IsUnresolvedTarget(edge.To) || edge.Meta[basetypes.MetaReceiverType] != nil {
				t.Fatalf("captured conditional call resolved: %#v", edge)
			}
			unresolvedCall = true
		}
		if edge.Line == 7 && edge.Kind == basetypes.EdgeReads && !basetypes.IsUnresolvedTarget(edge.To) {
			t.Fatalf("captured conditional field resolved: %#v", edge)
		}
		if edge.Line == 8 && edge.Kind == basetypes.EdgeReads && edge.Meta[basetypes.MetaReceiverType] == "CapturedAlpha" {
			shadowField = true
		}
	}
	if !unresolvedCall || !shadowField {
		t.Fatalf("closure facts missing: unresolvedCall=%v shadowField=%v", unresolvedCall, shadowField)
	}
}
