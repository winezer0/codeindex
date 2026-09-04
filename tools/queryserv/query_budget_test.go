package query

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

type summaryReaderOnly struct {
	graph_store.ContextReader
}

func TestCallQueriesReportStableTruncation(t *testing.T) {
	tests := []struct {
		name       string
		request    toolscontract.CallQueryRequest
		wantReason string
		wantNodes  int
		wantEdges  int
	}{
		{name: "scan budget", request: toolscontract.CallQueryRequest{Symbol: "main.go::Handle", Depth: 2, Limit: 5, ScanBudget: 1}, wantReason: truncationScanBudget, wantNodes: 2, wantEdges: 1},
		{name: "result limit", request: toolscontract.CallQueryRequest{Symbol: "main.go::Handle", Depth: 2, Limit: 1}, wantReason: truncationLimit, wantNodes: 2, wantEdges: 2},
		{name: "maximum depth", request: toolscontract.CallQueryRequest{Symbol: "main.go::Handle", Depth: 1, Limit: 5}, wantReason: truncationMaxDepth, wantNodes: 2, wantEdges: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := newTestService(t).FindCallees(context.Background(), test.request)
			if err != nil {
				t.Fatalf("FindCallees: %v", err)
			}
			if !result.Truncated || result.TruncationReason != test.wantReason ||
				result.ScannedNodes != test.wantNodes || result.ScannedEdges != test.wantEdges {
				t.Fatalf("result = %+v, want reason=%q nodes=%d edges=%d", result, test.wantReason, test.wantNodes, test.wantEdges)
			}
		})
	}
}
func TestCallPathsReportScanBudget(t *testing.T) {
	result, err := newTestService(t).TraceCallPath(context.Background(), toolscontract.CallPathRequest{
		Source: "main.go::Handle", Target: "std::os/exec::Command", ScanBudget: 1,
	})
	if err != nil {
		t.Fatalf("TraceCallPath: %v", err)
	}
	if len(result.Paths) != 0 || !result.Truncated || result.TruncationReason != truncationScanBudget ||
		result.ScannedNodes != 3 || result.ScannedEdges != 1 {
		t.Fatalf("result = %+v, want one-edge scan-budget truncation with source, target, and frontier nodes", result)
	}
}
func TestFileSummaryFastPathAndFallbackBudgetParity(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), testNodes(), testEdges())
	fastService, err := NewService(graph)
	if err != nil {
		t.Fatalf("NewService fast path: %v", err)
	}
	fallbackService, err := NewService(summaryReaderOnly{ContextReader: graph})
	if err != nil {
		t.Fatalf("NewService fallback: %v", err)
	}
	request := toolscontract.FileSummaryRequest{FilePath: "main.go", Limit: 20, ScanBudget: 3}
	fast, err := fastService.GetFileSummary(context.Background(), request)
	if err != nil {
		t.Fatalf("GetFileSummary fast path: %v", err)
	}
	fallback, err := fallbackService.GetFileSummary(context.Background(), request)
	if err != nil {
		t.Fatalf("GetFileSummary fallback: %v", err)
	}
	assertSummaryBudgetState(t, fast)
	assertSummaryBudgetState(t, fallback)
	assertStringSlice(t, nodeIDs(fast.Symbols), nodeIDs(fallback.Symbols))
	assertStringSlice(t, edgeStrings("", fast.Imports), edgeStrings("", fallback.Imports))
	assertStringSlice(t, edgeStrings("", fast.Calls), edgeStrings("", fallback.Calls))
	assertStringSlice(t, edgeStrings("", fast.DataFlows), edgeStrings("", fallback.DataFlows))
}
func assertSummaryBudgetState(t *testing.T, result toolscontract.FileSummaryResult) {
	t.Helper()
	if !result.Truncated || result.TruncationReason != truncationScanBudget ||
		result.ScannedNodes != 7 || result.ScannedEdges != 3 {
		t.Fatalf("summary = %+v, want stable scan-budget state", result)
	}
}
