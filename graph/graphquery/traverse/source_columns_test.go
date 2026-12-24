package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestDerivedRoutePreservesRegistrationColumn keeps registration coordinates independent of handler definitions.
func TestDerivedRoutePreservesRegistrationColumn(t *testing.T) {
	for _, column := range []int{0, 8, 26} {
		source := &basetypes.Edge{SourceFile: "routes.go", Line: 12, SourceCol: column}
		edge := derivedRouteEdge("route", "handler", source)
		require.Equal(t, "routes.go", edge.SourceFile)
		require.Equal(t, 12, edge.Line)
		require.Equal(t, column, edge.SourceCol)
		require.Equal(t, column, source.SourceCol)
	}
}
