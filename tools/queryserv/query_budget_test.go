package queryserv

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type summaryReaderOnly struct {
	graph_store.ContextReader
}

type summarySubgraphReader struct {
	graph_store.ContextReader
	nodes []*basetypes.Node
	edges []*basetypes.Edge
}

func (r summarySubgraphReader) GetFileSubGraphContext(context.Context, string) ([]*basetypes.Node, []*basetypes.Edge, error) {
	return r.nodes, r.edges, nil
}

func TestCallQueriesReportStableTruncation(t *testing.T) {
	tests := []struct {
		name       string
		request    toolscontract.CallQueryRequest
		wantReason string
		wantNodes  int
		wantEdges  int
	}{
		{name: "scan budget", request: toolscontract.CallQueryRequest{Symbol: "main.go::Handle", Depth: 2, Limit: 5, ScanBudget: 1}, wantReason: toolscontract.TruncationReasonScanBudget, wantNodes: 2, wantEdges: 1},
		{name: "result limit", request: toolscontract.CallQueryRequest{Symbol: "main.go::Handle", Depth: 2, Limit: 1}, wantReason: toolscontract.TruncationReasonLimit, wantNodes: 2, wantEdges: 2},
		{name: "maximum depth", request: toolscontract.CallQueryRequest{Symbol: "main.go::Handle", Depth: 1, Limit: 5}, wantReason: toolscontract.TruncationReasonMaxDepth, wantNodes: 2, wantEdges: 1},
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
	result, err := newTestService(t).QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
		SourceIDs: []string{"main.go::Handle"},
		TargetIDs: []string{"std::os/exec::Command"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			ScanBudget: 1,
		},
	})
	if err != nil {
		t.Fatalf("TraceCallPath: %v", err)
	}
	if len(result.Paths) != 0 || !result.Truncated || result.TruncationReason != toolscontract.TruncationReasonScanBudget ||
		result.ScannedNodes != 2 || result.ScannedEdges != 1 {
		t.Fatalf("result = %+v, want canonical one-edge scan-budget truncation", result)
	}
}
func TestFileSummaryRequiresSubGraphReader(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), testNodes(), testEdges())
	service, err := NewService(summaryReaderOnly{ContextReader: graph})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	request := toolscontract.FileSummaryRequest{FilePath: "main.go", Limit: 20, ScanBudget: 3}
	_, err = service.GetFileSummary(context.Background(), request)
	if !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("GetFileSummary error = %v, want %v", err, graph_store.ErrContextReaderUnavailable)
	}
}

func TestFileSummaryRejectsMissingEdgeOrigin(t *testing.T) {
	graph := graph_memory.New()
	service, err := NewService(summarySubgraphReader{
		ContextReader: graph,
		edges:         []*basetypes.Edge{{From: "source", To: "target", Kind: basetypes.EdgeCalls}},
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	_, err = service.GetFileSummary(context.Background(), toolscontract.FileSummaryRequest{FilePath: "main.go"})
	if !errors.Is(err, graph_store.ErrEdgeOriginMissing) {
		t.Fatalf("GetFileSummary error = %v, want %v", err, graph_store.ErrEdgeOriginMissing)
	}
}
func assertSummaryBudgetState(t *testing.T, result toolscontract.FileSummaryResult) {
	t.Helper()
	if !result.Truncated || result.TruncationReason != toolscontract.TruncationReasonScanBudget ||
		result.ScannedNodes != 7 || result.ScannedEdges != 3 {
		t.Fatalf("summary = %+v, want stable scan-budget state", result)
	}
}
