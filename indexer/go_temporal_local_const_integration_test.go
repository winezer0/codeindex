package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoTemporalLocalConstStaysUnconfirmedAfterIndexing checks Phase 1-3 does not promote local const names.
func TestGoTemporalLocalConstStaysUnconfirmedAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "TemporalLocalConst.go" || edge.Kind != basetypes.EdgeCalls || edge.Meta[basetypes.MetaTemporalKind] != "activity" {
			continue
		}
		if edge.Meta[basetypes.MetaTemporalNameOrigin] != nil {
			t.Fatalf("indexed local constant became confirmed Temporal evidence: %v", edge.Meta)
		}
		return
	}
	t.Fatal("missing indexed Temporal activity dispatch")
}
