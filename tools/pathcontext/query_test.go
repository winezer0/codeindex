package pathcontext

import (
	"context"
	"testing"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

type contextStub struct {
	callables map[string]toolscontract.NodeInfo
	sources   map[string]string
}

func (s *contextStub) QueryFlowPaths(context.Context, toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	return toolscontract.FlowPathResult{}, nil
}

func (s *contextStub) GetEnclosingCallable(_ context.Context, req toolscontract.EnclosingCallableRequest) (toolscontract.EnclosingCallableResult, error) {
	return toolscontract.EnclosingCallableResult{Callable: s.callables[req.ID]}, nil
}

func (s *contextStub) ReadFile(_ context.Context, req toolscontract.ReadFileRequest) (toolscontract.ReadFileResult, error) {
	content := s.sources[req.FilePath]
	return toolscontract.ReadFileResult{SnapshotDigest: "whole-file-version", FilePath: req.FilePath, Content: content, StartLine: req.StartLine, EndLine: req.EndLine}, nil
}

func TestQueryPrioritizesEndpointsAndReturnsWholeUntrustedCallables(t *testing.T) {
	stub := &contextStub{
		callables: map[string]toolscontract.NodeInfo{
			"source": {ID: "source-fn", FilePath: "source.go", StartLine: 2, EndLine: 4},
			"middle": {ID: "middle-fn", FilePath: "middle.go", StartLine: 5, EndLine: 6},
			"sink":   {ID: "sink-fn", FilePath: "sink.go", StartLine: 8, EndLine: 9},
		},
		sources: map[string]string{"source.go": "source", "middle.go": "middle", "sink.go": "sink"},
	}
	service, err := New(stub, stub, stub)
	if err != nil {
		t.Fatal(err)
	}
	flow := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{NodeIDs: []string{"source", "middle", "sink"}}}},
	}
	result, err := service.Query(t.Context(), toolscontract.PathContextRequest{Flow: &flow, MaxCallables: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Callables) != 2 || result.Callables[0].Callable.ID != "source-fn" || result.Callables[1].Callable.ID != "sink-fn" {
		t.Fatalf("callables = %+v, want source then sink", result.Callables)
	}
	if !result.Callables[0].Untrusted || !result.Truncated {
		t.Fatalf("result = %+v, want untrusted source and callable-budget truncation", result)
	}
	if result.Callables[0].SnapshotDigest != "whole-file-version" {
		t.Fatal("callable context discarded the reader's full-file version")
	}
}

func TestQueryDropsWholeCallableWhenByteBudgetIsExceeded(t *testing.T) {
	stub := &contextStub{callables: map[string]toolscontract.NodeInfo{"source": {ID: "fn", FilePath: "main.go", StartLine: 1, EndLine: 1}}, sources: map[string]string{"main.go": "oversized"}}
	service, err := New(stub, stub, stub)
	if err != nil {
		t.Fatal(err)
	}
	flow := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{NodeIDs: []string{"source"}}}},
	}
	result, err := service.Query(t.Context(), toolscontract.PathContextRequest{Flow: &flow, MaxSourceBytes: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Callables) != 0 || len(result.Omissions) != 1 || result.Omissions[0].Reason != "source_byte_budget" {
		t.Fatalf("result = %+v", result)
	}
}

func TestQueryIncludesExplicitAnchorsWithoutFabricatingPath(t *testing.T) {
	stub := &contextStub{
		callables: map[string]toolscontract.NodeInfo{
			"source": {ID: "source-fn", FilePath: "source.go", StartLine: 1, EndLine: 1},
			"sink":   {ID: "sink-fn", FilePath: "sink.go", StartLine: 1, EndLine: 1},
		},
		sources: map[string]string{"source.go": "source", "sink.go": "sink"},
	}
	service, err := New(stub, stub, stub)
	if err != nil {
		t.Fatal(err)
	}
	flow := toolscontract.FlowPathResult{}
	result, err := service.Query(t.Context(), toolscontract.PathContextRequest{
		Flow: &flow, SourceIDs: []string{"source"}, SinkIDs: []string{"sink"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Flow.Paths) != 0 || len(result.Callables) != 2 || result.Callables[0].Relations[0] != "source" || result.Callables[1].Relations[0] != "sink" {
		t.Fatalf("result = %+v, want anchor source without graph path", result)
	}
}
