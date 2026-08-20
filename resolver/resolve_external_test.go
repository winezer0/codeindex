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
			assert.Equal(t, tc.want, shouldPreserveResolvedExternalCall(edge, target))
		})
	}
}

// TestResolveStructuredExternalCall verifies that import-path evidence survives
// when the external package is not indexed locally.
func TestResolveStructuredExternalCall(t *testing.T) {
	argCount := basetypes.ExactArity(1)
	edge := &basetypes.Edge{
		Kind: basetypes.EdgeCalls, Source: basetypes.SourceImport,
		To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Query", Method: "Query", PkgName: "net/url", Language: basetypes.LanguageGo, ArgCount: &argCount}.ToNodeID(),
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	if !resolveStructuredExternalCall(edge, target) {
		t.Fatal("expected structured external call to resolve")
	}
	if edge.Origin != basetypes.OriginASTInferred {
		t.Fatalf("expected ast_inferred origin, got %s", edge.Origin)
	}
	if edge.Source != basetypes.SourceStd {
		t.Fatalf("expected std source, got %s", edge.Source)
	}
	if !basetypes.ParseUnifiedNodeID(edge.To).IsResolved {
		t.Fatal("expected resolved external target")
	}
}
