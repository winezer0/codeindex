package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptUnknownMemberKeepsUnresolvedField checks Phase 1-3 field endpoints.
func TestTypeScriptUnknownMemberKeepsUnresolvedField(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seen := map[basetypes.EdgeKind]bool{}
	known := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "UnknownMember.ts" || (edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites) {
			continue
		}
		if edge.Line == 7 && edge.Kind == basetypes.EdgeReads {
			if basetypes.IsUnresolvedTarget(edge.To) || basetypes.ToNodeFromID(edge.To).Name != "x" {
				t.Fatalf("typed KnownBox.x did not resolve: %#v", edge)
			}
			known = true
			continue
		}
		if edge.Line != 3 && edge.Line != 4 {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if !basetypes.IsUnresolvedTarget(edge.To) || target.NodeKind != basetypes.KindField || target.Name != "x" {
			t.Fatalf("unknown member claimed KnownBox.x: %#v", edge)
		}
		seen[edge.Kind] = true
	}
	if !seen[basetypes.EdgeReads] || !seen[basetypes.EdgeWrites] || !known {
		t.Fatalf("indexed member facts=%v known=%t", seen, known)
	}
}
