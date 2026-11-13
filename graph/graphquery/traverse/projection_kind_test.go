package traverse

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestObserveStatsCountsProjectionByKindOnly(t *testing.T) {
	stats := QueryStats{}
	observeStats(&stats, []*basetypes.Edge{
		{From: "abstract", To: "concrete", Kind: basetypes.EdgeMethodDispatchTo},
		{From: "caller", To: "callee", Kind: basetypes.EdgeCalls, Vias: []string{basetypes.ViaGRPCStub}},
	})
	if stats.ProjectionEdges != 1 {
		t.Fatalf("projection edge count = %d, want 1", stats.ProjectionEdges)
	}
}
func TestUniqueEdgesDoesNotSplitEvidenceByVia(t *testing.T) {
	edges, err := uniqueEdges([]*basetypes.Edge{
		{From: "caller", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "call.go", Line: 12, Vias: []string{basetypes.ViaGRPCStub}},
		{From: "caller", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "call.go", Line: 12, Vias: []string{basetypes.ViaTemporalStub}},
	})
	if err != nil || len(edges) != 1 {
		t.Fatalf("unique edges = %d, want 1 when only Via differs", len(edges))
	}
}
