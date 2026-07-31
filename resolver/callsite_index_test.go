package resolver

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestBuildCallsiteIndex(t *testing.T) {
	edges := []*basetypes.Edge{
		{Kind: basetypes.EdgeCalls, SourceFile: "pkg\\main.go", Line: 12},
		{Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go", Line: 12},
		{Kind: basetypes.EdgeArgOf, SourceFile: "pkg/main.go", Line: 12},
	}

	index := buildCallsiteIndex(edges)

	require.Len(t, index, 1)
	require.Len(t, index[callsiteKey{file: "pkg/main.go", line: 12}], 2)
}
