package contracts

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestHandlerBindingPreservesRegistrationColumn never substitutes the action definition position.
func TestHandlerBindingPreservesRegistrationColumn(t *testing.T) {
	store := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	action := &basetypes.Node{Kind: basetypes.KindMethod, Name: "show", ScopeID: "scope", FilePath: "users.rb", StartLine: 30, StartCol: 3}
	contract := &basetypes.Node{Kind: basetypes.KindContract, Name: "GET /users", ScopeID: "scope", FilePath: "routes.rb", StartLine: 8, StartCol: 12}
	for _, node := range []*basetypes.Node{action, contract} {
		node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID = "workspace", "repo", ".", scopeID
		node.InitNodeID()
	}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{action, contract}, nil))
	require.NoError(t, addHandlerProvideEdge(t.Context(), store, action, contract))
	edges, err := store.GetOutEdgesContext(t.Context(), action.ID)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, "routes.rb", edges[0].SourceFile)
	require.Equal(t, 8, edges[0].Line)
	require.Equal(t, 12, edges[0].SourceCol)
}
