package graph_store_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestMaterializeResolvedNodeCanonicalizesPersistedIdentity(t *testing.T) {
	node, err := graph_store.MaterializeResolvedNode(basetypes.ToNode{
		ID:         "NODE::stale",
		IsResolved: true,
		NodeKind:   basetypes.KindMethod,
		Method:     "Serve",
		TypeName:   "Handler",
		PkgName:    "api",
		ScopeID:    "scope-1",
		Alias:      "local",
	})
	require.NoError(t, err)
	require.Equal(t, "Serve", node.Name)
	require.NotEqual(t, "NODE::stale", node.ID)
	require.True(t, node.HasNativeIdentity())
	parsed := node.IdentityTarget()
	require.Equal(t, node.Name, parsed.Name)
	require.Empty(t, parsed.Method)
	require.Empty(t, parsed.Alias)
}
func TestMaterializeResolvedNodeRejectsUnresolvedTarget(t *testing.T) {
	_, err := graph_store.MaterializeResolvedNode(basetypes.ToNode{NodeKind: basetypes.KindFunction})
	require.ErrorIs(t, err, graph_store.ErrMaterializeUnresolvedTarget)
}

func TestMaterializeExternalNodeCompletesQualifiedIdentity(t *testing.T) {
	node, err := graph_store.MaterializeExternalNode(basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "net/http",
		TypeName: "ResponseWriter", Language: basetypes.LanguageGo, IsResolved: true,
	})
	require.NoError(t, err)
	require.Equal(t, "net/http.ResponseWriter.Write", node.QualName)
	require.True(t, node.HasNativeIdentity())
	require.Equal(t, node.QualName, node.IdentityTarget().QualName)

	explicit := basetypes.CanonicalExternalTarget(basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "run", PkgName: "pkg", QualName: "catalog.run",
	})
	require.Equal(t, "catalog.run", explicit.QualName)
}
