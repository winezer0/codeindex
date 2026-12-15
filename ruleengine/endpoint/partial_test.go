package endpoint

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type interruptedSource struct {
	querySource
	cancel context.CancelFunc
}

// QueryNodes interrupts a live pattern scan immediately after one materialized page.
func (source *interruptedSource) QueryNodes(ctx context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	result, err := source.querySource.QueryNodes(ctx, request)
	source.cancel()
	return result, err
}

// TestPatternInterruptionPreservesEvidence distinguishes cancellation from budget truncation.
func TestPatternInterruptionPreservesEvidence(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	node := toolscontract.NodeInfo{ID: "handler", Name: "Handler", Kind: basetypes.KindFunction}
	source := &interruptedSource{cancel: cancel, querySource: querySource{pages: map[int]toolscontract.NodeCatalogResult{0: {
		CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot", Truncated: true, NextOffset: 1}, Nodes: []toolscontract.NodeInfo{node},
	}}}}
	actual, err := Resolve(ctx, source, Request{Selector: "*Handler*"})
	expectedCandidates := []toolscontract.SymbolCandidate{{Node: node, MatchReason: patternMatchReason, IdentityConstrained: true}}
	if !errors.Is(err, context.Canceled) || !actual.Incomplete || actual.Resolution.Truncated ||
		actual.Resolution.ResolutionState != toolscontract.SymbolResolutionStateIncomplete || !reflect.DeepEqual(actual.Candidates, expectedCandidates) || !reflect.DeepEqual(actual.Resolution.Candidates, expectedCandidates) {
		t.Fatalf("result = %#v, %v", actual, err)
	}
}

// TestPatternLanguageScope uses one combined enumeration without multiplying the scan budget.
func TestPatternLanguageScope(t *testing.T) {
	languages := []string{basetypes.LanguageGo, basetypes.LanguagePython}
	source := &querySource{}
	if _, err := Resolve(context.Background(), source, Request{Selector: "*Handler*", PatternLanguages: languages}); err != nil {
		t.Fatal(err)
	}
	if len(source.requests) != 1 || !reflect.DeepEqual(source.requests[0].Languages, languages) {
		t.Fatalf("requests = %#v", source.requests)
	}
	source.requests[0].Languages[0] = "changed"
	if !reflect.DeepEqual(languages, []string{basetypes.LanguageGo, basetypes.LanguagePython}) {
		t.Fatalf("caller languages mutated: %v", languages)
	}
}

// TestPatternForeignSnapshot rejects continuation nodes before admitting their identities.
func TestPatternForeignSnapshot(t *testing.T) {
	first := toolscontract.NodeInfo{ID: "first", Name: "Handler", Kind: basetypes.KindFunction}
	foreign := toolscontract.NodeInfo{ID: "foreign", Name: "Handler", Kind: basetypes.KindFunction}
	source := &querySource{pages: map[int]toolscontract.NodeCatalogResult{
		0: {CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot-a", Truncated: true, NextOffset: 1}, Nodes: []toolscontract.NodeInfo{first}},
		1: {CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot-b"}, Nodes: []toolscontract.NodeInfo{foreign}},
	}}
	actual, err := Discover(t.Context(), source, Request{Selector: "Handler"})
	expected := []toolscontract.SymbolCandidate{{Node: first, MatchReason: patternMatchReason, IdentityConstrained: true}}
	if !errors.Is(err, toolscontract.ErrRevisionMismatch) || !actual.Incomplete || !reflect.DeepEqual(actual.Candidates, expected) {
		t.Fatalf("foreign catalog admitted: %#v error=%v", actual, err)
	}
}

// TestPatternOversizedPage never consumes nodes beyond the caller's catalog budget.
func TestPatternOversizedPage(t *testing.T) {
	first := toolscontract.NodeInfo{ID: "first", Name: "Handler", Kind: basetypes.KindFunction}
	second := first
	second.ID = "second"
	source := &querySource{pages: map[int]toolscontract.NodeCatalogResult{0: {CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Nodes: []toolscontract.NodeInfo{first, second}}}}
	actual, err := Discover(t.Context(), source, Request{Selector: "Handler", Limit: 1})
	expected := []toolscontract.SymbolCandidate{{Node: first, MatchReason: patternMatchReason, IdentityConstrained: true}}
	if err != nil || !actual.Incomplete || !actual.Resolution.Truncated || !reflect.DeepEqual(actual.Candidates, expected) {
		t.Fatalf("catalog budget lost: %#v error=%v", actual, err)
	}
}
