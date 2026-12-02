package queryserv

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

func TestSearchCodeExpandsIdentifierTerms(t *testing.T) {
	svc := newTestService(t)
	hits, err := svc.SearchCode(context.Background(), toolscontract.SearchCodeRequest{Query: "run_command", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].Node.Name != "RunCommand" {
		t.Fatalf("hits = %+v, want RunCommand first", hits)
	}
	if len(hits[0].MatchedTerms) < 2 {
		t.Fatalf("matched terms = %v, want identifier expansion", hits[0].MatchedTerms)
	}
}
func TestSearchCodeAppliesFilters(t *testing.T) {
	svc := newTestService(t)
	hits, err := svc.SearchCode(context.Background(), toolscontract.SearchCodeRequest{Query: "Handle", Language: "python"})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("hits = %+v, want no cross-language result", hits)
	}
}
func TestRepositoryToolsRequireConfiguredRoot(t *testing.T) {
	svc, err := NewService(graph_memory.New())
	if err != nil {
		t.Fatal(err)
	}
	checks := []func() error{
		func() error { _, err := svc.GrepCode(t.Context(), toolscontract.GrepCodeRequest{}); return err },
		func() error { _, err := svc.ReadFile(t.Context(), toolscontract.ReadFileRequest{}); return err },
		func() error { _, err := svc.GlobFiles(t.Context(), toolscontract.GlobFilesRequest{}); return err },
	}
	for _, check := range checks {
		if err := check(); !errors.Is(err, toolscontract.ErrSearchRootRequired) {
			t.Fatalf("repository tool error = %v", err)
		}
	}
	if _, err := svc.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{}); !errors.Is(err, toolscontract.ErrEmptyQuery) {
		t.Fatalf("empty graph query error = %v", err)
	}
	if _, err := svc.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{Symbol: "symbol", QueryType: "unknown"}); err == nil {
		t.Fatal("unknown graph query accepted")
	}
}
func TestGraphQueryProjectsTaintPaths(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_taint_paths", Symbol: "input", Target: "cmd", Depth: 8})
	if err != nil {
		t.Fatal(err)
	}
	if result.QueryType != "find_taint_paths" || len(result.Paths) == 0 || len(result.Paths[0].Edges) == 0 {
		t.Fatalf("taint graph result = %#v", result)
	}
	if _, err := svc.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_taint_paths", Symbol: "input"}); !errors.Is(err, toolscontract.ErrEmptyQuery) {
		t.Fatalf("missing target error = %v", err)
	}
}

func TestGraphQueryForwardsEndpointSlotBindings(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{
		QueryType: "find_taint_paths", Symbol: "input", Target: "cmd", Depth: 8,
		SourceReturnIndexes: map[string][]int{testHandleParamID: {0}},
		TargetArgIndexes:    map[string][]int{testRunParamID: {3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 0 || len(result.Gaps) == 0 || result.Gaps[0].Code != "no_path" {
		t.Fatalf("slot-bound taint graph result = %#v, want constrained no_path", result)
	}
}

func TestGraphQueryAppliesCallBudget(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{
		QueryType: "find_callees", Symbol: "main.go::Handle", Depth: 3,
		Budget: toolscontract.FlowQueryBudget{MaxNodes: 32, MaxEdges: 1, MaxCandidates: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || result.TruncationReason != toolscontract.TruncationReasonScanBudget || result.ScannedEdges != 1 {
		t.Fatalf("graph query = %+v, want one-edge budget truncation", result)
	}
}
