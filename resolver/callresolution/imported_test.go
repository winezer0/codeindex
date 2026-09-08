package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveImportedCandidate verifies imported-call evidence precedence.
func TestResolveImportedCandidate(t *testing.T) {
	t.Parallel()
	a := &basetypes.Node{ID: "a"}
	b := &basetypes.Node{ID: "b"}
	tests := []struct {
		name      string
		request   ImportedCandidateRequest
		wantMatch ImportedMatch
		wantID    string
		wantCount int
	}{
		{name: "unique path", request: ImportedCandidateRequest{Facts: []ImportedCandidateFact{{Node: a, PathMatch: true}, {Node: b, Reachable: true}}}, wantMatch: ImportedMatchPath, wantID: "a"},
		{name: "ambiguous path falls through", request: ImportedCandidateRequest{Facts: []ImportedCandidateFact{{Node: a, PathMatch: true}, {Node: b, PathMatch: true, Reachable: true}}}, wantMatch: ImportedMatchReachable, wantID: "b"},
		{name: "repository", request: ImportedCandidateRequest{Facts: []ImportedCandidateFact{{Node: a, SameRepository: true}}}, wantMatch: ImportedMatchRepository, wantID: "a"},
		{name: "external workspace", request: ImportedCandidateRequest{WorkspaceScoped: true, Facts: []ImportedCandidateFact{{Node: a, SameWorkspace: true, CallerRepo: true}, {Node: b, SameWorkspace: true}}}, wantMatch: ImportedMatchWorkspace, wantID: "b"},
		{name: "workspace fallback", request: ImportedCandidateRequest{WorkspaceScoped: true, Facts: []ImportedCandidateFact{{Node: a, SameWorkspace: true, CallerRepo: true}}}, wantMatch: ImportedMatchWorkspaceFallback, wantID: "a"},
		{name: "workspace miss", request: ImportedCandidateRequest{WorkspaceScoped: true, Facts: []ImportedCandidateFact{{Node: a}}}, wantMatch: ImportedMatchWorkspaceFallback},
		{name: "fallback", request: ImportedCandidateRequest{Facts: []ImportedCandidateFact{{Node: a}, {Node: nil}, {Node: b}}}, wantMatch: ImportedMatchFallback, wantCount: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveImportedCandidate(test.request)
			if got.Match != test.wantMatch || len(got.Candidates) != test.wantCount || got.Candidate != nil && got.Candidate.ID != test.wantID || got.Candidate == nil && test.wantID != "" {
				t.Fatalf("ResolveImportedCandidate() = %#v, want match %q candidate %q count %d", got, test.wantMatch, test.wantID, test.wantCount)
			}
		})
	}
}
