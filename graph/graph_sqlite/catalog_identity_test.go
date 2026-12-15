package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestCatalogIdentityProjection preserves order, scope and coordinates without decoding unrelated facts.
func TestCatalogIdentityProjection(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	for _, id := range []string{"c", "a", "b"} {
		require.NoError(t, store.AddNodeContext(t.Context(), &basetypes.Node{
			ID: id, Kind: basetypes.KindFunction, Name: "Handler", QualName: "app.Handler", Language: "go",
			FilePath: "app.go", StartLine: 2, StartCol: 3, EndLine: 10, EndCol: 4, PkgName: "app",
			Meta: map[string]any{basetypes.MetaDoc: "documentation", basetypes.MetaValueFlowDiagnostics: []string{"full evidence"}},
		}))
	}
	query := graph_store.NodeQuery{Kinds: []string{"FUNCTION"}, Languages: []string{"GO"}, Limit: 1, Offset: 1}
	full, err := store.QueryNodesContext(t.Context(), query)
	require.NoError(t, err)
	require.Len(t, full, 1)
	query.IdentityOnly = true
	identities, err := store.QueryNodesContext(t.Context(), query)
	require.NoError(t, err)
	require.Equal(t, []*basetypes.Node{graph_store.CatalogNodeIdentity(full[0])}, identities)
	require.Equal(t, "b", identities[0].ID)
	_, err = store.db.Exec(`UPDATE nodes SET meta=? WHERE id=?`, []byte("invalid metadata"), "a")
	require.NoError(t, err)
	query.Limit, query.Offset = 0, 0
	identities, err = store.QueryNodesContext(t.Context(), query)
	require.NoError(t, err)
	require.Len(t, identities, 3)
	query.IdentityOnly = false
	_, err = store.QueryNodesContext(t.Context(), query)
	require.Error(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	query.IdentityOnly = true
	_, err = store.QueryNodesContext(ctx, query)
	require.ErrorIs(t, err, context.Canceled)
}
