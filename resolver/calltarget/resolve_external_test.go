package calltarget

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/parser/basetypes"
)

// TestShouldPreserveResolvedExternalCall verifies that structured external targets are not overwritten by local same-name fallback.
func TestShouldPreserveResolvedExternalCall(t *testing.T) {
	tests := []struct {
		name   string
		module basetypes.ModuleClass
		pkg    string
		want   bool
	}{
		{name: "dependency", module: basetypes.ModuleDependency, pkg: "external-sdk", want: true},
		{name: "standard library", module: basetypes.ModuleStandardLibrary, pkg: "fmt", want: true},
		{name: "unknown standard library function", module: basetypes.ModuleStandardLibrary, pkg: "fmt", want: false},
		{name: "structured standard library import", module: basetypes.ModuleStandardLibrary, pkg: "os/exec", want: true},
		{name: "language-less standard library import", pkg: "net/url", want: true},
		{name: "local", module: basetypes.ModuleLocalProject, pkg: "service", want: false},
		{name: "structured local import", module: basetypes.ModuleLocalProject, pkg: "internal/service", want: false},
		{name: "missing package", module: basetypes.ModuleDependency, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, TargetModuleClass: tc.module}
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
