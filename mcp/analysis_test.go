package mcp

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/entrypoints"
	"github.com/winezer0/parser/basetypes"
)

func TestFindEntrypoints(t *testing.T) {
	tests := []struct {
		name         string
		req          FindEntrypointsRequest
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
			req:     FindEntrypointsRequest{RepoPrefix: "other"},
			wantIDs: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := newAnalysisService(t).FindEntrypoints(tc.req)
			if err != nil {
				t.Fatalf("FindEntrypoints: %v", err)
			}
			assertStringSlice(t, entrypointIDs(result.Findings), tc.wantIDs)
			if tc.wantEvidence && len(result.Findings[0].Evidence) != 1 {
				t.Fatalf("framework entry evidence = %+v, want one edge", result.Findings[0].Evidence)
			}
		})
	}
}

func TestDeadCodeCandidates(t *testing.T) {
	tests := []struct {
		name    string
		service *Service
		req     DeadCodeCandidatesRequest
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
			req:     DeadCodeCandidatesRequest{IncludeTests: true},
			wantIDs: []string{"main.go::Unused", "unused_test.go::TestUnused"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.service.DeadCodeCandidates(tc.req)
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
	service, err := NewService(readerOnly{Reader: newAnalysisStore()})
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
	runtime := node("runtime::http", basetypes.KindBuiltin, "http", "runtime.go", 1)
	store.AddBatch(
		[]*basetypes.Node{handle, mainFunc, live, unused, testUnused, runtime},
		[]*basetypes.Edge{
			frameworkEntry(runtime.ID, handle.ID),
			edge(handle.ID, live.ID, basetypes.EdgeCalls, 5),
		},
	)
	return store
}

func frameworkEntry(from, to string) *basetypes.Edge {
	entry := edge(from, to, basetypes.EdgeFrameworkEntry, 1)
	entry.Via = basetypes.ViaFrameworkEntry
	return entry
}

type readerOnly struct {
	graph_store.Reader
}

func entrypointIDs(findings []EntrypointFinding) []string {
	ids := make([]string, 0, len(findings))
	for _, finding := range findings {
		ids = append(ids, finding.Node.ID)
	}
	return ids
}

func deadCodeIDs(candidates []DeadCodeCandidate) []string {
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.Node.ID)
	}
	return ids
}
