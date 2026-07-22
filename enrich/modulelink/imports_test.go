package modulelink

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestModulePathMatcherMatch verifies that the module path matcher matches by longest path prefix.
func TestModulePathMatcherMatch(t *testing.T) {
	matcher := newModulePathMatcher([]string{
		"@scope/pkg",
		"@scope/pkg/sub",
		"lodash",
		"react",
	})

	tests := []struct {
		name       string
		importPath string
		want       string
	}{
		{name: "exact", importPath: "react", want: "react"},
		{name: "nested", importPath: "lodash/fp/map", want: "lodash"},
		{name: "longest scoped", importPath: "@scope/pkg/sub/runtime", want: "@scope/pkg/sub"},
		{name: "scoped parent", importPath: "@scope/pkg/utils", want: "@scope/pkg"},
		{name: "boundary", importPath: "reactive/core", want: ""},
		{name: "empty", importPath: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, matcher.match(tt.importPath))
		})
	}
}
