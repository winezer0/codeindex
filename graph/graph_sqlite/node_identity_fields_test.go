package graph_sqlite

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestOpaqueNodeIdentityFieldsSurviveSQLiteReopen verifies each scanner using fields that the ID cannot supply.
func TestOpaqueNodeIdentityFieldsSurviveSQLiteReopen(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "identity.sqlite")
	writer, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, writer.Close()) })
	node := &basetypes.Node{
		Kind: basetypes.KindModule, Name: "dependency", PkgName: "example.com/dependency",
		Language: basetypes.LanguageGo, Version: "v2.0.0", SystemLayer: basetypes.SystemLayerStdlib,
		Meta: map[string]any{basetypes.MetaVersion: "obsolete"},
	}
	node.ID = node.IdentityTarget().NativeNodeID()
	require.NoError(t, writer.AddNodeContext(ctx, node))
	require.NoError(t, writer.Seal(ctx))

	reader, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })
	check := func(got *basetypes.Node) error {
		require.NotNil(t, got)
		require.Equal(t, node.ID, got.ID)
		require.True(t, node.IdentityTarget().SameNodeIdentity(got.IdentityTarget()))
		require.Equal(t, "v2.0.0", got.Version)
		require.Equal(t, basetypes.SystemLayerStdlib, got.SystemLayer)
		return nil
	}
	resolved, err := reader.GetNodeContext(ctx, node.ID)
	require.NoError(t, err)
	require.NoError(t, check(resolved))
	bulk, err := reader.GetNodesByIDsWithoutValueFlowDiagnosticsContext(ctx, []string{node.ID})
	require.NoError(t, err)
	require.NoError(t, check(bulk[node.ID]))
	require.NoError(t, reader.StreamAuditProjectionContext(ctx, check, func(*basetypes.Edge) error { return nil }))
}
