package analysiscontract

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestIsRequestBindingCategory(t *testing.T) {
	for _, test := range []struct {
		category string
		want     bool
	}{
		{SemanticCategoryQueryGet, true},
		{SemanticCategoryFormValue, true},
		{SemanticCategoryPathValue, true},
		{SemanticCategoryHeaderValue, true},
		{SemanticCategoryBodyValue, true},
		{SemanticCategoryCookieValue, true},
		{SemanticCategoryRequestBinding, true},
		{"response_encode", false},
		{"", false},
	} {
		t.Run(test.category, func(t *testing.T) {
			if got := IsRequestBindingCategory(test.category); got != test.want {
				t.Fatalf("IsRequestBindingCategory(%q) = %v, want %v", test.category, got, test.want)
			}
		})
	}
}

func TestIsRequestSourceReturn(t *testing.T) {
	valid := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, SourceFile: "handler.go", Line: 12,
		Meta: map[string]any{
			basetypes.MetaSemanticCategory: SemanticCategoryQueryGet,
			basetypes.MetaCallerCallable:   "handler",
			basetypes.MetaCallSiteID:       "call-site",
			basetypes.MetaReturnPosition:   0,
		}}
	withSourcePosition := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, SourceFile: "handler.go", Line: 12,
		Meta: map[string]any{
			basetypes.MetaSemanticCategory: SemanticCategoryQueryGet,
			basetypes.MetaCallerCallable:   "handler",
			basetypes.MetaReturnPosition:   0,
		}}
	tests := []struct {
		name string
		edge *basetypes.Edge
		want bool
	}{
		{name: "nil edge", edge: nil, want: false},
		{name: "call identity", edge: valid, want: true},
		{name: "source position identity", edge: withSourcePosition, want: true},
		{name: "missing caller", edge: &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
			basetypes.MetaSemanticCategory: SemanticCategoryQueryGet, basetypes.MetaReturnPosition: 0,
		}}, want: false},
		{name: "missing return slot", edge: &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
			basetypes.MetaSemanticCategory: SemanticCategoryQueryGet, basetypes.MetaCallerCallable: "handler",
		}}, want: false},
		{name: "missing call identity and position", edge: &basetypes.Edge{Meta: map[string]any{
			basetypes.MetaSemanticCategory: SemanticCategoryQueryGet, basetypes.MetaCallerCallable: "handler",
			basetypes.MetaReturnPosition: 0,
		}}, want: false},
		{name: "unknown category", edge: &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, SourceFile: "handler.go", Line: 12,
			Meta: map[string]any{basetypes.MetaSemanticCategory: "opaque", basetypes.MetaCallerCallable: "handler", basetypes.MetaReturnPosition: 0,
				basetypes.MetaCallSiteID: "call-site"}}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsRequestSourceReturn(test.edge); got != test.want {
				t.Fatalf("IsRequestSourceReturn() = %v, want %v", got, test.want)
			}
		})
	}
}
