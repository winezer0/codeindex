package queryserv

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryBudgetPreservesHighestPriorityTruncation(t *testing.T) {
	tracker := newQueryBudgetTracker(2)
	if !tracker.allowNode() || tracker.allowEdges(2) != 0 || !tracker.stats.truncated {
		t.Fatalf("tracker = %#v", tracker)
	}
	tracker.stats.truncate(toolscontract.TruncationReasonMaxDepth)
	if tracker.stats.truncationReason != toolscontract.TruncationReasonScanBudget || tracker.allowNode() {
		t.Fatalf("priority/remaining = %#v", tracker)
	}
	tracker = newQueryBudgetTracker(4)
	tracker.consumeResult(1, 1, true, toolscontract.TruncationReasonLimit)
	if tracker.stats.scannedNodes != 1 || tracker.stats.scannedEdges != 1 || tracker.stats.truncationReason != toolscontract.TruncationReasonLimit {
		t.Fatalf("consumed tracker = %#v", tracker)
	}
}
func TestQueryBoundaryHelpers(t *testing.T) {
	if !sameGraphPath(`dir\a.go`, "dir/a.go") || countEdges([]*basetypes.Edge{nil, {Kind: basetypes.EdgeCalls}, {Kind: basetypes.EdgeReferences}}, basetypes.EdgeCalls) != 1 {
		t.Fatal("graph path or edge counting mismatch")
	}
	if callerContext(nil) != nil || callerContext(context.Background()) != nil {
		t.Fatal("healthy caller context rejected")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if callerContext(cancelled) == nil {
		t.Fatal("cancelled caller context accepted")
	}
	unknown, err := (*Service)(nil).Environment(t.Context())
	if err != nil || unknown.Backend != "unknown" {
		t.Fatalf("unknown environment = %#v, %v", unknown, err)
	}
	service, err := NewService(graph_memory.New())
	if err != nil {
		t.Fatal(err)
	}
	environment, err := service.Environment(t.Context())
	if err != nil || environment.Backend == "" {
		t.Fatalf("environment = %#v, %v", environment, err)
	}
}
