package entrypoint

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestEntrypointPreservesSourceRange keeps complete and unknown coordinates intact.
func TestEntrypointPreservesSourceRange(t *testing.T) {
	for _, column := range []int{0, 13} {
		node := &basetypes.Node{FilePath: "routes.cs", StartLine: 4, EndLine: 7, StartCol: column, EndCol: column}
		info := nodeInfo(node)
		require.Equal(t, node.FilePath, info.FilePath)
		require.Equal(t, node.StartLine, info.StartLine)
		require.Equal(t, node.EndLine, info.EndLine)
		require.Equal(t, column, info.StartCol)
		require.Equal(t, column, info.EndCol)
	}
}
