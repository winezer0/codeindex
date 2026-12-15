package graph_store

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCatalogNodeIdentity excludes proof payloads and owns its returned identity.
func TestCatalogNodeIdentity(t *testing.T) {
	require.Nil(t, CatalogNodeIdentity(nil))
	node := &basetypes.Node{ID: "handler", Name: "Handler", Kind: basetypes.KindFunction,
		Meta:         map[string]any{basetypes.MetaDoc: "complete proof"},
		AccessScopes: []basetypes.AccessScopeFact{{}}, AccessScopeState: basetypes.AccessScopeStateUnknown}
	identity := CatalogNodeIdentity(node)
	require.Equal(t, &basetypes.Node{ID: "handler", Name: "Handler", Kind: basetypes.KindFunction}, identity)
	identity.Name = "changed"
	require.Equal(t, "Handler", node.Name)
	require.Equal(t, "complete proof", node.Meta[basetypes.MetaDoc])
}
