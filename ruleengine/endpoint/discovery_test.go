package endpoint

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestDiscoveryRetainsSameNameRoots distinguishes enumeration from single-symbol identity admission.
func TestDiscoveryRetainsSameNameRoots(t *testing.T) {
	nodes := []toolscontract.NodeInfo{
		{ID: "first", Name: "execve", QualName: "unistd.h.execve", Kind: basetypes.KindFunction},
		{ID: "second", Name: "execve", QualName: "unistd.h.execve", Kind: basetypes.KindFunction},
		{ID: "other", Name: "Other", Kind: basetypes.KindFunction},
	}
	source := &querySource{pages: map[int]toolscontract.NodeCatalogResult{0: {CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Nodes: nodes}}}
	actual, err := Discover(t.Context(), source, Request{Selector: "execve"})
	expected := []toolscontract.SymbolCandidate{{Node: nodes[0], MatchReason: patternMatchReason, IdentityConstrained: true}, {Node: nodes[1], MatchReason: patternMatchReason, IdentityConstrained: true}}
	if err != nil || actual.Incomplete || !reflect.DeepEqual(actual.Candidates, expected) || source.resolveRequest.Query != "" {
		t.Fatalf("result=%#v identity request=%#v error=%v", actual, source.resolveRequest, err)
	}
}

// TestDiscoveryFilters permits explicit noncallable kinds without admitting wrong packages or kinds.
func TestDiscoveryFilters(t *testing.T) {
	filters := &rule.EndpointFilters{Kinds: []string{string(basetypes.KindType)}, Packages: []string{"app"}}
	node := toolscontract.NodeInfo{ID: "class", Name: "Builder", Kind: basetypes.KindType, Package: "app"}
	source := &querySource{pages: map[int]toolscontract.NodeCatalogResult{0: {CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Nodes: []toolscontract.NodeInfo{node,
		{ID: "wrong_kind", Name: "Builder", Kind: basetypes.KindFunction, Package: "app"},
		{ID: "wrong_package", Name: "Builder", Kind: basetypes.KindType, Package: "foreign"},
	}}}}
	actual, err := Discover(t.Context(), source, Request{Selector: "Builder", Filters: filters})
	expected := []toolscontract.SymbolCandidate{{Node: node, MatchReason: patternMatchReason, IdentityConstrained: true}}
	if err != nil || !reflect.DeepEqual(actual.Candidates, expected) || !reflect.DeepEqual(source.requests[0].Kinds, []basetypes.NodeKind{basetypes.KindType}) {
		t.Fatalf("result=%#v query=%#v error=%v", actual, source.requests, err)
	}
}

// TestDiscoveryErrors preserves validation and same-page partial evidence on backend failure.
func TestDiscoveryErrors(t *testing.T) {
	for _, test := range []struct {
		name     string
		ctx      context.Context
		source   Source
		selector string
	}{
		{name: "nil_context"},
		{name: "nil_source", ctx: t.Context()},
		{name: "bad_selector", ctx: t.Context(), source: &querySource{}, selector: "["},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Discover(test.ctx, test.source, Request{Selector: test.selector}); err == nil {
				t.Fatal("invalid discovery boundary accepted")
			}
		})
	}
	failure := errors.New("partial catalog failure")
	node := toolscontract.NodeInfo{ID: "partial", Name: "Target", Kind: basetypes.KindFunction}
	source := &querySource{err: failure, pages: map[int]toolscontract.NodeCatalogResult{0: {Nodes: []toolscontract.NodeInfo{node}}}}
	actual, err := Discover(t.Context(), source, Request{Selector: "Target"})
	expected := []toolscontract.SymbolCandidate{{Node: node, MatchReason: patternMatchReason, IdentityConstrained: true}}
	if !errors.Is(err, failure) || !actual.Incomplete || actual.Resolution.Truncated || !reflect.DeepEqual(actual.Candidates, expected) {
		t.Fatalf("partial result=%#v error=%v", actual, err)
	}
}
