package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
)

func TestConstantValuesUseScopeAndCanonicalFileKeys(t *testing.T) {
	g := New()
	ctx := context.Background()
	scopeA := registerMemoryTestScope(t, g, "a")
	scopeB := registerMemoryTestScope(t, g, "b")
	require.NoError(t, g.BulkSetConstantValuesContext(ctx, scopeA, []graph_store.ConstantValueRow{{
		NodeID: "shared", FilePath: `src\./main.go`, Value: "a",
	}}))
	require.NoError(t, g.BulkSetConstantValuesContext(ctx, scopeB, []graph_store.ConstantValueRow{{
		NodeID: "shared", FilePath: "src/main.go", Value: "b",
	}}))

	values, err := g.ConstantValuesByNodeIDsContext(ctx, scopeA, []string{"shared"})
	require.NoError(t, err)
	require.Equal(t, "a", values["shared"])
	values, err = g.ConstantValuesByNodeIDsContext(ctx, scopeB, []string{"shared"})
	require.NoError(t, err)
	require.Equal(t, "b", values["shared"])

	require.NoError(t, g.DeleteConstantValuesByFilesContext(ctx, scopeA, []string{"src/main.go"}))
	values, err = g.ConstantValuesByNodeIDsContext(ctx, scopeB, []string{"shared"})
	require.NoError(t, err)
	require.Equal(t, "b", values["shared"])
}
