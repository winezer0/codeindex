package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestConstantValuesUseScopeAndCanonicalFileKeys(t *testing.T) {
	g := New()
	ctx := context.Background()
	scopeA := registerMemoryTestScope(t, g, "a")
	scopeB := registerMemoryTestScope(t, g, "b")
	nodes := map[string]*basetypes.Node{}
	for _, scopeID := range []string{scopeA, scopeB} {
		registered, found, err := g.GetScopeContext(ctx, scopeID)
		require.NoError(t, err)
		require.True(t, found)
		node := &basetypes.Node{Kind: basetypes.KindConstant, Name: "shared", FilePath: "src/main.go", ScopeID: scopeID, WorkspaceID: registered.WorkspaceID, RepoPrefix: registered.RepoPrefix, ProjectID: registered.ProjectID}
		node.InitNodeID()
		require.NoError(t, g.AddNodeContext(ctx, node))
		nodes[scopeID] = node
	}

	require.NoError(t, g.BulkSetConstantValuesContext(ctx, scopeA, []graph_store.ConstantValueRow{{
		NodeID: nodes[scopeA].ID, FilePath: `src\./main.go`, Value: "a",
	}}))
	require.NoError(t, g.BulkSetConstantValuesContext(ctx, scopeB, []graph_store.ConstantValueRow{{
		NodeID: nodes[scopeB].ID, FilePath: "src/main.go", Value: "b",
	}}))
	values, err := g.ConstantValuesByNodeIDsContext(ctx, scopeA, []string{nodes[scopeA].ID})
	require.NoError(t, err)
	require.Equal(t, "a", values[nodes[scopeA].ID])
	values, err = g.ConstantValuesByNodeIDsContext(ctx, scopeB, []string{nodes[scopeB].ID})
	require.NoError(t, err)
	require.Equal(t, "b", values[nodes[scopeB].ID])
	require.NoError(t, g.DeleteConstantValuesByFilesContext(ctx, scopeA, []string{"src/main.go"}))
	values, err = g.ConstantValuesByNodeIDsContext(ctx, scopeB, []string{nodes[scopeB].ID})
	require.NoError(t, err)
	require.Equal(t, "b", values[nodes[scopeB].ID])
}
