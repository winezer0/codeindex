package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/parser/basetypes"
)

// TestShouldPreserveResolvedExternalCall 验证结构化外部目标不会被本地同名回退覆盖。
func TestShouldPreserveResolvedExternalCall(t *testing.T) {
	tests := []struct {
		name   string
		source string
		pkg    string
		want   bool
	}{
		{name: "dependency", source: basetypes.SourceDep, pkg: "external-sdk", want: true},
		{name: "standard library", source: basetypes.SourceStd, pkg: "fmt", want: true},
		{name: "local", source: basetypes.SourceLocal, pkg: "service", want: false},
		{name: "missing package", source: basetypes.SourceDep, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, Source: tc.source}
			target := basetypes.ToNode{IsResolved: true, PkgName: tc.pkg}
			assert.Equal(t, tc.want, shouldPreserveResolvedExternalCall(edge, target))
		})
	}
}
