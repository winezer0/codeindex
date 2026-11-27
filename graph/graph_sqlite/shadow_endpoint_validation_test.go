package graph_sqlite

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestShadowEndpointValidationUsesEarlierBatchIDs(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
	require.NoError(t, err)
	from := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "From", FilePath: "main.go",
		WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
		ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
	})
	to := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "To", FilePath: "main.go",
		WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
		ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
	})

	require.NoError(t, store.BeginShadowLoadContext(context.Background()))
	require.NoError(t, store.AddShadowBatchContext(context.Background(), []*basetypes.Node{from}, nil))
	require.True(t, store.shadowEndpoints.contains(from.ID))
	require.NoError(t, store.AddShadowBatchContext(context.Background(), []*basetypes.Node{to}, []*basetypes.Edge{{
		From: from.ID, To: to.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1,
	}}))
	require.True(t, store.shadowEndpoints.contains(to.ID))
	require.NoError(t, store.FinishShadowLoadContext(context.Background()))
	require.Empty(t, store.shadowEndpoints.ids, "the cache is scoped to one shadow transaction")

	edges, err := store.GetOutEdgesContext(context.Background(), from.ID)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, to.ID, edges[0].To)
}

func TestShadowEndpointCacheResetsAfterAbort(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
	require.NoError(t, err)
	node := canonicalSQLiteTestNode(&basetypes.Node{
		ID: "temporary", Kind: basetypes.KindFunction, Name: "Temporary", FilePath: "main.go",
		WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
		ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
	})

	require.NoError(t, store.BeginShadowLoadContext(context.Background()))
	require.NoError(t, store.AddShadowBatchContext(context.Background(), []*basetypes.Node{node}, nil))
	require.True(t, store.shadowEndpoints.contains(node.ID))
	require.NoError(t, store.AbortShadowLoadContext(context.Background()))
	require.Empty(t, store.shadowEndpoints.ids)

	storedNode, err := store.GetNodeContext(context.Background(), node.ID)
	require.NoError(t, err)
	require.Nil(t, storedNode, "rolled-back IDs must not leak into persistent data")
}

func TestShadowEndpointCacheRemainsBounded(t *testing.T) {
	var cache shadowEndpointCache
	for index := 0; index < shadowEndpointCacheCapacity+1; index++ {
		cache.add(strconv.Itoa(index + 1))
	}
	require.Len(t, cache.ids, shadowEndpointCacheCapacity)
	require.False(t, cache.contains(strconv.Itoa(1)), "the oldest entry is evicted")
	require.True(t, cache.contains(strconv.Itoa(shadowEndpointCacheCapacity+1)))
}
