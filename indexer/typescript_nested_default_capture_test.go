package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptNestedDefaultCapturePersists checks indexed parameter closure ownership.
func TestTypeScriptNestedDefaultCapturePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	closures := []*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && filepath.Base(node.FilePath) == "NestedDefaultCapture.ts" && node.Kind == basetypes.KindClosure {
			closures = append(closures, node)
		}
	}
	if len(closures) != 2 {
		t.Fatalf("indexed nested default closures=%d, want 2", len(closures))
	}
	outer, inner := closures[0], closures[1]
	if outer.StartCol > inner.StartCol {
		outer, inner = inner, outer
	}
	captures, member := 0, 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "NestedDefaultCapture.ts" {
			continue
		}
		if edge.Kind == basetypes.EdgeCaptures && edge.Meta[basetypes.MetaName] == "secret" {
			if edge.From != inner.ID {
				t.Fatalf("wrong default capture owner: %#v", edge)
			}
			captures++
		}
		if edge.Kind == basetypes.EdgeMemberOf && edge.From == inner.ID && edge.To == outer.ID {
			member++
		}
	}
	if captures != 1 || member != 1 {
		t.Fatalf("nested captures=%d member_of=%d", captures, member)
	}
}
