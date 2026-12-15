package endpoint

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type querySource struct {
	resolution     toolscontract.ResolveSymbolCandidatesResult
	err            error
	pages          map[int]toolscontract.NodeCatalogResult
	requests       []toolscontract.NodeCatalogRequest
	resolveRequest toolscontract.ResolveSymbolCandidatesRequest
	batchRequests  []toolscontract.NodeBatchRequest
	batchResult    *toolscontract.NodeBatchResult
	batchErr       error
}

// GetNodes restores selected fixture identities without generating new evidence.
func (source *querySource) GetNodes(_ context.Context, request toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error) {
	source.batchRequests = append(source.batchRequests, request)
	if source.batchResult != nil || source.batchErr != nil {
		if source.batchResult == nil {
			return toolscontract.NodeBatchResult{}, source.batchErr
		}
		return *source.batchResult, source.batchErr
	}
	result := toolscontract.NodeBatchResult{SnapshotIdentity: request.ExpectedSnapshotIdentity}
	byID := make(map[string]toolscontract.NodeInfo)
	for _, page := range source.pages {
		for _, node := range page.Nodes {
			byID[node.ID] = node
		}
	}
	for _, id := range request.IDs {
		if node, ok := byID[id]; ok {
			result.Nodes = append(result.Nodes, node)
		}
	}
	return result, nil
}

// ResolveSymbolCandidates returns controlled identity evidence for admission tests.
func (source *querySource) ResolveSymbolCandidates(_ context.Context, request toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
	source.resolveRequest = request
	return source.resolution, source.err
}

// QueryNodes records public paging and snapshot constraints.
func (source *querySource) QueryNodes(_ context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	source.requests = append(source.requests, request)
	page := source.pages[request.Offset]
	if request.IdentityOnly {
		page.Nodes = append([]toolscontract.NodeInfo(nil), page.Nodes...)
		for i := range page.Nodes {
			page.Nodes[i].Meta = nil
		}
	}
	return page, source.err
}

// TestAdmission keeps precise identity, qualified candidates, and diagnostic-only suggestions distinct.
func TestAdmission(t *testing.T) {
	bare := toolscontract.SymbolCandidate{Node: toolscontract.NodeInfo{ID: "bare"}, ExactMatch: true}
	qualified := toolscontract.SymbolCandidate{Node: toolscontract.NodeInfo{ID: "qualified"}, QualifiedIdentity: true}
	constrained := toolscontract.SymbolCandidate{Node: toolscontract.NodeInfo{ID: "constrained"}, IdentityConstrained: true}
	fuzzy := toolscontract.SymbolCandidate{Node: toolscontract.NodeInfo{ID: "fuzzy"}}
	for _, test := range []struct {
		name       string
		resolution toolscontract.ResolveSymbolCandidatesResult
		accepted   []toolscontract.SymbolCandidate
		incomplete bool
	}{
		{name: "unique_exact", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateExact, Candidates: []toolscontract.SymbolCandidate{bare}}, accepted: []toolscontract.SymbolCandidate{bare}},
		{name: "ambiguous_exact", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateAmbiguous, Candidates: []toolscontract.SymbolCandidate{bare, fuzzy}}, incomplete: true},
		{name: "qualified_and_constrained", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateConstrainedCandidates, Candidates: []toolscontract.SymbolCandidate{qualified, constrained}}, accepted: []toolscontract.SymbolCandidate{qualified, constrained}},
		{name: "truncated_exact", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateIncomplete, Candidates: []toolscontract.SymbolCandidate{bare}, Truncated: true}, incomplete: true},
		{name: "fuzzy", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateFuzzy, Candidates: []toolscontract.SymbolCandidate{fuzzy}}, incomplete: true},
		{name: "missing_node", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateExact, Candidates: []toolscontract.SymbolCandidate{{QualifiedIdentity: true}}}, incomplete: true},
		{name: "no_match", resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateNoMatch}},
		{name: "unknown", incomplete: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := &querySource{resolution: test.resolution}
			request := Request{Selector: "example.Target", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo}, Limit: 3}
			actual, err := Resolve(context.Background(), source, request)
			expected := Result{Resolution: test.resolution, Candidates: test.accepted, Incomplete: test.incomplete}
			if err != nil || !reflect.DeepEqual(actual, expected) {
				t.Fatalf("Resolve() = %#v, %v; want %#v", actual, err, expected)
			}
			expectedRequest := toolscontract.ResolveSymbolCandidatesRequest{Query: request.Selector, Scope: request.Scope, Limit: 3}
			if source.resolveRequest != expectedRequest {
				t.Fatalf("request = %#v; want %#v", source.resolveRequest, expectedRequest)
			}
		})
	}
}

// TestResolveErrors verifies caller failures without invoking fallback searches.
func TestResolveErrors(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	failure := errors.New("native query failed")
	for _, test := range []struct {
		name     string
		ctx      context.Context
		source   Source
		selector string
		expected string
	}{
		{name: "nil_context", expected: contextRequired},
		{name: "cancelled", ctx: cancelled, expected: context.Canceled.Error()},
		{name: "nil_source", ctx: context.Background(), expected: sourceRequired},
		{name: "invalid_pattern", ctx: context.Background(), source: &querySource{}, selector: "[", expected: "invalid endpoint regex \"[\": error parsing regexp: missing closing ]: `[`"},
		{name: "native_literal_failure", ctx: context.Background(), source: &querySource{err: failure}, selector: "Literal", expected: failure.Error()},
		{name: "native_pattern_failure", ctx: context.Background(), source: &querySource{err: failure}, selector: "*Pattern*", expected: failure.Error()},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Resolve(test.ctx, test.source, Request{Selector: test.selector})
			if err == nil || err.Error() != test.expected {
				t.Fatalf("error = %v; want %q", err, test.expected)
			}
		})
	}
}

// TestPatternPaging pins continuation, deduplicates IDs, and preserves pattern identity.
func TestPatternPaging(t *testing.T) {
	first := toolscontract.NodeInfo{ID: "first", Name: "Handler", Kind: basetypes.KindFunction}
	second := toolscontract.NodeInfo{ID: "second", Name: "Handler", Kind: basetypes.KindClosure}
	source := &querySource{pages: map[int]toolscontract.NodeCatalogResult{
		0: {CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot", Truncated: true, NextOffset: 2}, Nodes: []toolscontract.NodeInfo{first, {ID: "noise", Name: "Other", Kind: basetypes.KindMethod}}},
		2: {CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Nodes: []toolscontract.NodeInfo{first, second, {ID: "file", Name: "Handler", Kind: basetypes.KindFile}, {Name: "Handler", Kind: basetypes.KindFunction}}},
	}}
	scope := toolscontract.ScopeFilter{Language: basetypes.LanguageGo, Package: "example/pkg", WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope"}
	actual, err := Resolve(context.Background(), source, Request{Selector: "*Handler*", Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	candidates := []toolscontract.SymbolCandidate{{Node: first, MatchReason: patternMatchReason, IdentityConstrained: true}, {Node: second, MatchReason: patternMatchReason, IdentityConstrained: true}}
	expected := Result{Candidates: candidates, Resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateConstrainedCandidates, Candidates: candidates, CandidateCount: 2}}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("result = %#v; want %#v", actual, expected)
	}
	firstRequest := patternCatalogRequest(Request{Scope: scope})
	firstRequest.Limit = patternPageSize
	secondRequest := firstRequest
	secondRequest.Offset, secondRequest.ExpectedSnapshotIdentity = 2, "snapshot"
	if !reflect.DeepEqual(source.requests, []toolscontract.NodeCatalogRequest{firstRequest, secondRequest}) {
		t.Fatalf("requests = %#v", source.requests)
	}
}

// TestPatternLimits retains partial candidates and rejects stalled continuations.
func TestPatternLimits(t *testing.T) {
	for _, test := range []struct {
		name          string
		page          toolscontract.NodeCatalogResult
		limit         int
		expectedError string
		incomplete    bool
	}{
		{name: "complete_absence"},
		{name: "node_budget", limit: 1, page: toolscontract.NodeCatalogResult{Nodes: []toolscontract.NodeInfo{{ID: "x", Name: "X", Kind: basetypes.KindFunction}}, CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot", Truncated: true, NextOffset: 1}}, incomplete: true},
		{name: "stalled", page: toolscontract.NodeCatalogResult{Nodes: []toolscontract.NodeInfo{{ID: "x", Name: "X", Kind: basetypes.KindFunction}}, CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot", Truncated: true}}, incomplete: true, expectedError: invalidNextPage},
		{name: "empty_continuation", page: toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{Truncated: true, NextOffset: 1}}, incomplete: true, expectedError: invalidNextPage},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := &querySource{pages: map[int]toolscontract.NodeCatalogResult{0: test.page}}
			actual, err := Resolve(context.Background(), source, Request{Selector: "X*", Limit: test.limit})
			message := ""
			if err != nil {
				message = err.Error()
			}
			if message != test.expectedError || actual.Incomplete != test.incomplete || actual.Resolution.Truncated != test.incomplete {
				t.Fatalf("result = %#v, %q", actual, message)
			}
			if test.name == "node_budget" && !reflect.DeepEqual(actual.Candidates, []toolscontract.SymbolCandidate{{Node: test.page.Nodes[0], MatchReason: patternMatchReason, IdentityConstrained: true}}) {
				t.Fatalf("partial candidates = %#v", actual.Candidates)
			}
		})
	}
}
