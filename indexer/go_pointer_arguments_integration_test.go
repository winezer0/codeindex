package indexer_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoPointerArgumentsSurviveIndexing checks raw declaration evidence survives Phase 1-3.
func TestGoPointerArgumentsSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "PointerArguments.go" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		got := edge.Meta[basetypes.MetaArgTypes]
		want := []string{"**PointerArgumentItem", "PointerArgumentItem"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("argument hints=%#v, want %#v", got, want)
		}
		if edge.Line != 10 {
			t.Fatalf("call line=%d, want 10", edge.Line)
		}
		return
	}
	t.Fatal("missing indexed pointer call")
}
