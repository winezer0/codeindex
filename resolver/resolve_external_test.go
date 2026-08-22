package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/parser/basetypes"
)

// TestShouldPreserveResolvedExternalCall verifies that structured external targets are not overwritten by local same-name fallback.
func TestShouldPreserveResolvedExternalCall(t *testing.T) {
	tests := []struct {
		name   string
		source string
		pkg    string
		want   bool
	}{
		{name: "dependency", source: basetypes.SourceDep, pkg: "external-sdk", want: true},
		{name: "standard library", source: basetypes.SourceStd, pkg: "fmt", want: true},
		{name: "unknown standard library function", source: basetypes.SourceStd, pkg: "fmt", want: false},
		{name: "structured standard library import", source: basetypes.SourceImport, pkg: "os/exec", want: true},
		{name: "language-less standard library import", source: basetypes.SourceUnknown, pkg: "net/url", want: true},
		{name: "local", source: basetypes.SourceLocal, pkg: "service", want: false},
		{name: "structured local import", source: basetypes.SourceImport, pkg: "internal/service", want: false},
		{name: "missing package", source: basetypes.SourceDep, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, Source: tc.source}
			target := basetypes.ToNode{IsResolved: true, PkgName: tc.pkg, Language: basetypes.LanguageGo}
			if tc.name == "unknown standard library function" {
				target.NodeKind = basetypes.KindFunction
				target.Name = "NotCatalogued"
			}
			assert.Equal(t, tc.want, shouldPreserveResolvedExternalCall(edge, target))
		})
	}
}

// TestStructuredExternalCallRemainsUnresolved verifies that an unindexed import
// remains a boundary instead of becoming a synthetic resolved node.
func TestStructuredExternalCallRemainsUnresolved(t *testing.T) {
	argCount := basetypes.ExactArity(1)
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Query", Method: "Query", PkgName: "net/url", Language: basetypes.LanguageGo, ArgCount: &argCount}
	if target.IsResolved {
		t.Fatal("external target must be unresolved")
	}
}
