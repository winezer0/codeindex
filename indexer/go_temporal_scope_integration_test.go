package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoTemporalScopeSurvivesIndexing checks scope and literal decoding in persisted dispatch evidence.
func TestGoTemporalScopeSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	found := false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "TemporalScope.go" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if edge.Meta[basetypes.MetaTemporalName] == "Wrong" {
			t.Fatalf("closure name leaked: %#v", edge.Meta)
		}
		if edge.Line != 9 {
			continue
		}
		if edge.Meta[basetypes.MetaTemporalName] != "Daily/Task" {
			t.Fatalf("dispatch metadata=%#v", edge.Meta)
		}
		found = true
	}
	if !found {
		t.Fatal("missing indexed dispatch")
	}
}
