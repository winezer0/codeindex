package entrypoint_test

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	queryservice "github.com/winezer0/codeindex/tools/queryservice"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestFindEntrypoints(t *testing.T) {
	tests := []struct {
		name         string
		req          toolscontract.FindEntrypointsRequest
		wantIDs      []string
		wantEvidence bool
	}{
		{name: "framework and main entries", wantIDs: []string{"main.go::GET /", "main.go::main"}, wantEvidence: true},
		{name: "repository filter", req: toolscontract.FindEntrypointsRequest{RepoPrefix: "other"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := newAnalysisService(t).FindEntrypoints(context.Background(), tc.req)
			if err != nil {
				t.Fatalf("FindEntrypoints: %v", err)
			}
			assertStringSlice(t, entrypointIDs(result.Findings), tc.wantIDs)
			if tc.wantEvidence && (len(result.Findings[0].Evidence) != 1 || result.Findings[0].Evidence[0].Type != "provides" || result.Findings[0].Evidence[0].Detail != "GET /") {
				t.Fatalf("framework entry evidence = %+v, want one edge", result.Findings[0].Evidence)
			}
			if tc.wantEvidence && result.Findings[0].Category != toolscontract.EntrypointCategoryRoute {
				t.Fatalf("framework entry category = %q, want route", result.Findings[0].Category)
			}
			if tc.wantEvidence && len(result.Findings) > 1 && result.Findings[1].Category != toolscontract.EntrypointCategoryFunction {
				t.Fatalf("language main category = %q, want function", result.Findings[1].Category)
			}
		})
	}
}

func TestFindEntrypointsSupportsOffsetTotalAndCaseInsensitiveLanguage(t *testing.T) {
	result, err := newAnalysisService(t).FindEntrypoints(context.Background(), toolscontract.FindEntrypointsRequest{Language: "GO", Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("FindEntrypoints: %v", err)
	}
	if result.Total != 2 || len(result.Findings) != 1 || result.Findings[0].Node.ID != "main.go::main" {
		t.Fatalf("result = %+v, want total 2 and second finding main", result)
	}
}

func TestFindEntrypointsReportsBudgetFields(t *testing.T) {
	svc := newAnalysisService(t)
	result, err := svc.FindEntrypoints(context.Background(), toolscontract.FindEntrypointsRequest{})
	if err != nil {
		t.Fatalf("FindEntrypoints: %v", err)
	}
	if result.ScannedNodes == 0 || result.Truncated || !result.TotalExact {
		t.Fatalf("result = %+v, want complete scan", result)
	}
	result, err = svc.FindEntrypoints(context.Background(), toolscontract.FindEntrypointsRequest{Limit: 1})
	if err != nil {
		t.Fatalf("FindEntrypoints: %v", err)
	}
	if len(result.Findings) != 1 || !result.Truncated || result.TruncationReason != toolscontract.TruncationReasonLimit || !result.TotalExact {
		t.Fatalf("result = %+v, want pagination truncation", result)
	}
}

func newAnalysisService(t *testing.T) *queryservice.Service {
	t.Helper()
	service, err := queryservice.NewService(newAnalysisStore(t))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return service
}

func newAnalysisStore(t *testing.T) *graph_memory.Graph {
	store := graph_memory.New()
	handle := testNode("main.go::Handle", basetypes.KindFunction, "Handle", "main.go", 3)
	mainFunc := testNode("main.go::main", basetypes.KindFunction, "main", "main.go", 10)
	mainFunc.PkgName = "main"
	mainFunc.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(0))
	route := testNode("main.go::GET /", basetypes.KindContract, "GET /", "main.go", 2)
	route.Meta = map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP, basetypes.MetaRole: string(basetypes.ContractRoleProvider)}
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{handle, mainFunc, route}, []*basetypes.Edge{testEdge(handle.ID, route.ID, basetypes.EdgeProvides, 1)}); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	return store
}

func testNode(id string, kind basetypes.NodeKind, name, file string, line int) *basetypes.Node {
	return &basetypes.Node{ID: id, Kind: kind, Name: name, FilePath: file, StartLine: line, EndLine: line, Language: basetypes.LanguageGo}
}

func testEdge(from, to string, kind basetypes.EdgeKind, line int) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: kind, SourceFile: "main.go", Line: line, Origin: basetypes.OriginASTResolved}
}

func entrypointIDs(findings []toolscontract.EntrypointFinding) []string {
	ids := make([]string, 0, len(findings))
	for _, finding := range findings {
		ids = append(ids, finding.Node.ID)
	}
	return ids
}

func assertStringSlice(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d: got %v", len(got), len(want), got)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("item %d = %q, want %q: got %v", i, got[i], want[i], got)
		}
	}
}
