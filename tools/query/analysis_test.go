package query

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/entrypoints"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

func TestFindEntrypoints(t *testing.T) {
	tests := []struct {
		name         string
		req          toolscontract.FindEntrypointsRequest
		wantIDs      []string
		wantEvidence bool
	}{
		{
			name:         "framework and main entries",
			wantIDs:      []string{"main.go::Handle", "main.go::main"},
			wantEvidence: true,
		},
		{
			name:    "repository filter",
			req:     toolscontract.FindEntrypointsRequest{RepoPrefix: "other"},
			wantIDs: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := newAnalysisService(t).FindEntrypoints(context.Background(), tc.req)
			if err != nil {
				t.Fatalf("FindEntrypoints: %v", err)
			}
			assertStringSlice(t, entrypointIDs(result.Findings), tc.wantIDs)
			if tc.wantEvidence && (len(result.Findings[0].Evidence) != 1 || result.Findings[0].Evidence[0].Type != "provides") {
				t.Fatalf("framework entry evidence = %+v, want one edge", result.Findings[0].Evidence)
			}
		})
	}
}
func TestFindEntrypointsReportsBudgetFields(t *testing.T) {
	svc := newAnalysisService(t)
	t.Run("reports scanned nodes", func(t *testing.T) {
		result, err := svc.FindEntrypoints(context.Background(), toolscontract.FindEntrypointsRequest{})
		if err != nil {
			t.Fatalf("FindEntrypoints: %v", err)
		}
		if result.ScannedNodes == 0 {
			t.Fatalf("ScannedNodes = 0, want > 0")
		}
		if result.Truncated {
			t.Fatalf("Truncated = true, want false with default limit")
		}
	})
	t.Run("reports limit truncation", func(t *testing.T) {
		result, err := svc.FindEntrypoints(context.Background(), toolscontract.FindEntrypointsRequest{Limit: 1})
		if err != nil {
			t.Fatalf("FindEntrypoints: %v", err)
		}
		if len(result.Findings) != 1 {
			t.Fatalf("Findings = %d, want 1", len(result.Findings))
		}
		if !result.Truncated {
			t.Fatalf("Truncated = false, want true")
		}
		if result.TruncationReason != toolscontract.TruncationReasonLimit {
			t.Fatalf("TruncationReason = %q, want %q", result.TruncationReason, toolscontract.TruncationReasonLimit)
		}
	})
}
func TestDeadCodeCandidates(t *testing.T) {
	tests := []struct {
		name    string
		service *Service
		req     toolscontract.DeadCodeCandidatesRequest
		wantIDs []string
	}{
		{
			name:    "optimized dead-code capability excludes entries and tests",
			service: newAnalysisService(t),
			wantIDs: []string{"main.go::Unused"},
		},
		{
			name:    "generic fallback preserves dead-code result",
			service: newFallbackAnalysisService(t),
			wantIDs: []string{"main.go::Unused"},
		},
		{
			name:    "include tests returns test candidate",
			service: newAnalysisService(t),
			req:     toolscontract.DeadCodeCandidatesRequest{IncludeTests: true},
			wantIDs: []string{"main.go::Unused", "unused_test.go::TestUnused"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.service.DeadCodeCandidates(context.Background(), tc.req)
			if err != nil {
				t.Fatalf("DeadCodeCandidates: %v", err)
			}
			assertStringSlice(t, deadCodeIDs(result.Candidates), tc.wantIDs)
			for _, candidate := range result.Candidates {
				if candidate.Reason != "no incoming call edges" {
					t.Fatalf("reason = %q", candidate.Reason)
				}
			}
		})
	}
}
func TestDeadCodeCandidatesReportsBudgetFields(t *testing.T) {
	svc := newAnalysisService(t)
	result, err := svc.DeadCodeCandidates(context.Background(), toolscontract.DeadCodeCandidatesRequest{})
	if err != nil {
		t.Fatalf("DeadCodeCandidates: %v", err)
	}
	if result.ScannedNodes == 0 {
		t.Fatalf("ScannedNodes = 0, want > 0")
	}
	if result.Truncated {
		t.Fatalf("Truncated = true, want false with default limit")
	}
	t.Run("reports scan budget truncation", func(t *testing.T) {
		result, err := svc.FindEntrypoints(context.Background(), toolscontract.FindEntrypointsRequest{ScanBudget: 1})
		if err != nil {
			t.Fatalf("FindEntrypoints: %v", err)
		}
		if result.ScannedNodes != 1 || !result.Truncated || result.TruncationReason != toolscontract.TruncationReasonScanBudget {
			t.Fatalf("budget result = %+v, want one scanned node and scan-budget truncation", result)
		}
	})
	// Force truncation with limit=0 clamped to 1 candidate while 2 exist (include tests)
	result2, err := svc.DeadCodeCandidates(context.Background(), toolscontract.DeadCodeCandidatesRequest{IncludeTests: true, Limit: 1})
	if err != nil {
		t.Fatalf("DeadCodeCandidates: %v", err)
	}
	if len(result2.Candidates) != 1 {
		t.Fatalf("Candidates = %d, want 1", len(result2.Candidates))
	}
	if !result2.Truncated {
		t.Fatalf("Truncated = false, want true")
	}
	if result2.TruncationReason != toolscontract.TruncationReasonLimit {
		t.Fatalf("TruncationReason = %q, want %q", result2.TruncationReason, toolscontract.TruncationReasonLimit)
	}
}
func TestIsTestNodeMultiLanguage(t *testing.T) {
	tests := []struct {
		name     string
		node     *basetypes.Node
		wantTest bool
	}{
		// Go
		{name: "go test file", node: &basetypes.Node{FilePath: "pkg/handler_test.go", Language: "go"}, wantTest: true},
		{name: "go Test prefix", node: &basetypes.Node{FilePath: "main.go", Name: "TestHandler", Language: "go"}, wantTest: true},
		{name: "go Benchmark prefix", node: &basetypes.Node{FilePath: "main.go", Name: "BenchmarkHandler", Language: "go"}, wantTest: true},
		{name: "go normal func", node: &basetypes.Node{FilePath: "main.go", Name: "Handle", Language: "go"}, wantTest: false},
		// Python
		{name: "python test_ file", node: &basetypes.Node{FilePath: "tests/test_handler.py", Language: "python"}, wantTest: true},
		{name: "python _test.py suffix", node: &basetypes.Node{FilePath: "handler_test.py", Language: "python"}, wantTest: true},
		{name: "python test_ func", node: &basetypes.Node{FilePath: "tests.py", Name: "test_handler", Language: "python"}, wantTest: true},
		{name: "python normal func", node: &basetypes.Node{FilePath: "handler.py", Name: "handle", Language: "python"}, wantTest: false},
		// JavaScript/TypeScript
		{name: "js .test. file", node: &basetypes.Node{FilePath: "src/handler.test.js", Language: "javascript"}, wantTest: true},
		{name: "ts .spec. file", node: &basetypes.Node{FilePath: "src/handler.spec.ts", Language: "typescript"}, wantTest: true},
		{name: "js __tests__ dir", node: &basetypes.Node{FilePath: "src/__tests__/handler.js", Language: "javascript"}, wantTest: true},
		{name: "js __mocks__ dir", node: &basetypes.Node{FilePath: "src/__mocks__/handler.js", Language: "javascript"}, wantTest: true},
		{name: "js normal file", node: &basetypes.Node{FilePath: "src/handler.js", Language: "javascript"}, wantTest: false},
		// Java/Kotlin
		{name: "java Test suffix", node: &basetypes.Node{FilePath: "src/HandlerTest.java", Language: "java"}, wantTest: true},
		{name: "java Tests suffix", node: &basetypes.Node{FilePath: "src/HandlerTests.java", Language: "java"}, wantTest: true},
		{name: "kotlin Test suffix", node: &basetypes.Node{FilePath: "src/HandlerTest.kt", Language: "kotlin"}, wantTest: true},
		{name: "java test dir", node: &basetypes.Node{FilePath: "src/test/java/Handler.java", Language: "java"}, wantTest: true},
		{name: "java normal file", node: &basetypes.Node{FilePath: "src/main/Handler.java", Language: "java"}, wantTest: false},
		// C#
		{name: "csharp Tests suffix", node: &basetypes.Node{FilePath: "src/HandlerTests.cs", Language: "csharp"}, wantTest: true},
		{name: "csharp Test suffix", node: &basetypes.Node{FilePath: "src/HandlerTest.cs", Language: "csharp"}, wantTest: true},
		{name: "csharp normal", node: &basetypes.Node{FilePath: "src/Handler.cs", Language: "csharp"}, wantTest: false},
		// Rust
		{name: "rust test_ func", node: &basetypes.Node{FilePath: "src/lib.rs", Name: "test_handler", Language: "rust"}, wantTest: true},
		{name: "rust normal func", node: &basetypes.Node{FilePath: "src/lib.rs", Name: "handler", Language: "rust"}, wantTest: false},
		// PHP
		{name: "php Test suffix", node: &basetypes.Node{FilePath: "tests/HandlerTest.php", Language: "php"}, wantTest: true},
		{name: "php normal", node: &basetypes.Node{FilePath: "src/Handler.php", Language: "php"}, wantTest: false},
		// Nil
		{name: "nil node", node: nil, wantTest: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := isTestNode(tc.node)
			if got != tc.wantTest {
				t.Fatalf("isTestNode(%+v) = %v, want %v", tc.node, got, tc.wantTest)
			}
		})
	}
}
func newAnalysisService(t *testing.T) *Service {
	t.Helper()
	store := newAnalysisStore()
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return service
}
func newFallbackAnalysisService(t *testing.T) *Service {
	t.Helper()
	service, err := NewService(readerOnly{ContextReader: newAnalysisStore()})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return service
}
func newAnalysisStore() *graph_memory.Graph {
	store := graph_memory.New()
	handle := node("main.go::Handle", basetypes.KindFunction, "Handle", "main.go", 3)
	handle.Meta = map[string]any{entrypoints.MetaEntryKinds: []string{"http:handler"}}
	mainFunc := node("main.go::main", basetypes.KindFunction, "main", "main.go", 10)
	live := node("main.go::Live", basetypes.KindFunction, "Live", "main.go", 15)
	unused := node("main.go::Unused", basetypes.KindFunction, "Unused", "main.go", 20)
	testUnused := node("unused_test.go::TestUnused", basetypes.KindFunction, "TestUnused", "unused_test.go", 3)
	legacyOnly := node("legacy.go::Legacy", basetypes.KindFunction, "Legacy", "legacy.go", 3)
	legacyOnly.Meta = map[string]any{entrypoints.MetaEntryKinds: []string{"http:handler"}}
	runtime := node("runtime::http", basetypes.KindEvent, "http", "runtime.go", 1)
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{handle, mainFunc, live, unused, testUnused, legacyOnly, runtime},
		[]*basetypes.Edge{
			frameworkEntry(runtime.ID, handle.ID),
			frameworkEntry(runtime.ID, legacyOnly.ID),
			edge(handle.ID, runtime.ID, basetypes.EdgeProvides, 1),
			edge(handle.ID, live.ID, basetypes.EdgeCalls, 5),
		},
	)
	return store
}
func frameworkEntry(from, to string) *basetypes.Edge {
	entry := edge(from, to, basetypes.EdgeFrameworkEntry, 1)
	entry.Vias = []string{basetypes.ViaFrameworkEntry}
	return entry
}

type readerOnly struct {
	graph_store.ContextReader
}

func entrypointIDs(findings []toolscontract.EntrypointFinding) []string {
	ids := make([]string, 0, len(findings))
	for _, finding := range findings {
		ids = append(ids, finding.Node.ID)
	}
	return ids
}
func deadCodeIDs(candidates []toolscontract.DeadCodeCandidate) []string {
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.Node.ID)
	}
	return ids
}
