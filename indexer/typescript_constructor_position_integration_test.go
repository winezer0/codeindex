package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptSameLineConstructorSitesPersist keeps source positions and arity on resolved instantiations.
// It is a core edge-identity contract and intentionally runs in short mode.
func TestTypeScriptSameLineConstructorSitesPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var callerID, boxID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil {
			continue
		}
		if filepath.Base(node.FilePath) == "ConstructorSites.ts" && node.Kind == basetypes.KindFunction && node.Name == "makeBoxes" {
			callerID = node.ID
		}
		if filepath.Base(node.FilePath) == "lib.ts" && node.Kind == basetypes.KindType && node.Name == "Box" {
			boxID = node.ID
		}
	}
	if callerID == "" || boxID == "" {
		t.Fatalf("missing constructor endpoints: caller=%q box=%q", callerID, boxID)
	}
	wantArities := map[int]int{31: 1, 43: 0}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeInstantiates || edge.From != callerID || filepath.Base(edge.SourceFile) != "ConstructorSites.ts" {
			continue
		}
		if edge.Line != 3 || edge.To != boxID {
			t.Errorf("unexpected constructor edge: %+v", edge)
			continue
		}
		wantArity, ok := wantArities[edge.SourceCol]
		if !ok {
			t.Errorf("constructor source column=%d, want 31 or 43: %+v", edge.SourceCol, edge)
			continue
		}
		if edge.ArgCount == nil || !edge.ArgCount.IsExact() || edge.ArgCount.Min != wantArity {
			t.Errorf("constructor arity=%v at column %d, want exact %d", edge.ArgCount, edge.SourceCol, wantArity)
		}
		delete(wantArities, edge.SourceCol)
	}
	for column := range wantArities {
		t.Errorf("missing instantiation at source column %d", column)
	}
}
