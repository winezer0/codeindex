package codeanchor

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type testSource struct {
	nodes    []toolscontract.NodeInfo
	callable *toolscontract.NodeInfo
	queryErr error
	callErr  error
}

// QueryNodes returns detached native facts without adding a second lookup policy.
func (source *testSource) QueryNodes(context.Context, toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	return toolscontract.NodeCatalogResult{Nodes: source.nodes}, source.queryErr
}

// FindEnclosingCallableByRange supplies the explicit native fallback result.
func (source *testSource) FindEnclosingCallableByRange(context.Context, toolscontract.EnclosingCallableRangeRequest) (toolscontract.EnclosingCallableResult, error) {
	if source.callErr != nil {
		return toolscontract.EnclosingCallableResult{}, source.callErr
	}
	if source.callable == nil {
		return toolscontract.EnclosingCallableResult{}, toolscontract.ErrNodeNotFound
	}
	return toolscontract.EnclosingCallableResult{Callable: *source.callable}, nil
}

// TestResolveRanksOnlyEligibleFacts avoids counting unrelated file declarations as truncated matches.
func TestResolveRanksOnlyEligibleFacts(t *testing.T) {
	source := &testSource{nodes: []toolscontract.NodeInfo{
		{ID: "value", Kind: basetypes.KindVariable, FilePath: "main.go", StartLine: 10, EndLine: 10, StartCol: 8, EndCol: 12},
		{ID: "function", Kind: basetypes.KindFunction, FilePath: "main.go", StartLine: 8, EndLine: 12},
		{ID: "method", Kind: basetypes.KindMethod, FilePath: "main.go", StartLine: 9, EndLine: 11},
		{ID: "unrelated", Kind: basetypes.KindFunction, FilePath: "main.go", StartLine: 20, EndLine: 24},
	}}
	request := ResolveRequest{Range: SourceRange{FilePath: "main.go", StartLine: 10, StartCol: 8, EndLine: 10, EndCol: 12}, MaxCandidates: 3}
	result, err := Resolve(t.Context(), source, request)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := result.CandidateIDs(), []string{"value", "method", "function"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids=%v; want=%v", got, want)
	}
	if result.Status != StatusMatched || result.EligibleCandidates != 3 || len(result.GapCodes) != 0 {
		t.Fatalf("result=%#v", result)
	}
	binding := Bind(result.Candidates[0], rule.EndpointSink)
	if binding.MatchedNodeID != "value" || binding.TraversalNodeID != "" || binding.CarrierNodeID != "value" {
		t.Fatalf("binding=%#v", binding)
	}
	request.MaxCandidates = 2
	result, err = Resolve(t.Context(), source, request)
	if err != nil || !reflect.DeepEqual(result.CandidateIDs(), []string{"value", "method"}) || !reflect.DeepEqual(result.GapCodes, []string{GapCandidateTruncated}) || result.EligibleCandidates != 3 {
		t.Fatalf("bounded result=%#v error=%v", result, err)
	}
}

// TestResolveFallbackAndScope preserves callable fallback, missing evidence and explicit scope.
func TestResolveFallbackAndScope(t *testing.T) {
	request := ResolveRequest{Range: SourceRange{FilePath: "main.go", StartLine: 2, EndLine: 2}}
	for _, test := range []struct {
		name       string
		source     *testSource
		wantStatus string
		wantIDs    []string
		wantError  error
	}{
		{"fallback", &testSource{callable: &toolscontract.NodeInfo{ID: "function", Kind: basetypes.KindFunction, FilePath: "main.go", StartLine: 1, EndLine: 20}}, StatusCallableFallback, []string{"function"}, nil},
		{"code_only", &testSource{}, StatusCodeOnly, []string{}, nil},
		{"ambiguous", &testSource{nodes: []toolscontract.NodeInfo{
			{ID: "a", FilePath: "main.go", StartLine: 1, EndLine: 4, ScopeID: "a"},
			{ID: "b", FilePath: "main.go", StartLine: 1, EndLine: 4, ScopeID: "b"},
		}}, GapScopeAmbiguous, []string{}, toolscontract.ErrAmbiguousScope},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := Resolve(t.Context(), test.source, request)
			if !errors.Is(err, test.wantError) || result.Status != test.wantStatus || !reflect.DeepEqual(result.CandidateIDs(), test.wantIDs) {
				t.Fatalf("result=%#v error=%v", result, err)
			}
			if test.name == "fallback" {
				binding := Bind(result.Candidates[0], rule.EndpointSource)
				if binding.MatchedNodeID != "" || binding.TraversalNodeID != "function" {
					t.Fatalf("binding=%#v", binding)
				}
			}
		})
	}
}
