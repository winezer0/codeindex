package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func canonicalSQLiteTestNode(node *basetypes.Node) *basetypes.Node {
	if node != nil {
		node.InitID()
	}
	return node
}

func TestScopedEdgeEndpointContractKeepsUnresolvedTargetsOutOfNodes(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	source := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.go",
		StartLine: 1, StartCol: 1, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})
	require.NoError(t, s.AddNodeContext(ctx, source))
	unresolved := (basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Missing", ScopeID: scopeID,
	}).ToNodeID()
	require.True(t, basetypes.IsCanonicalUnresolvedTarget(unresolved))
	require.NoError(t, s.AddEdgeContext(ctx, &basetypes.Edge{
		From: source.ID, To: unresolved, Kind: basetypes.EdgeCalls,
	}))

	edges, err := s.EdgesWithUnresolvedTargetContext(ctx)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, unresolved, edges[0].To)
	node, err := s.GetNodeContext(ctx, unresolved)
	require.NoError(t, err)
	require.Nil(t, node)
	count, err := s.NodeCountContext(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, count)

	err = s.AddEdgeContext(ctx, &basetypes.Edge{From: unresolved, To: unresolved, Kind: basetypes.EdgeCalls})
	require.ErrorIs(t, err, graph_store.ErrPersistedEdgeEndpoint)

	badNode := &basetypes.Node{ID: unresolved, Kind: basetypes.KindFunction, Name: "Missing", ScopeID: scopeID}
	err = s.AddNodeContext(ctx, badNode)
	require.ErrorIs(t, err, graph_store.ErrPersistedNodeUnresolved)
}

func TestScopedEdgeEndpointContractAllowsUnscopedUnresolvedModule(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	source := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindImport, Name: "yaml", FilePath: "main.go",
		StartLine: 4, StartCol: 1, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})
	require.NoError(t, s.AddNodeContext(ctx, source))
	unresolved := (basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "yaml.v3", PkgName: "gopkg.in/yaml.v3",
		Language: basetypes.LanguageGo, Version: "v3.0.1",
	}).ToNodeID()
	require.True(t, basetypes.IsCanonicalUnresolvedTarget(unresolved))
	require.NoError(t, s.AddEdgeContext(ctx, &basetypes.Edge{
		From: source.ID, To: unresolved, Kind: basetypes.EdgeDependsOnModule,
		SourceFile: source.FilePath, Line: source.StartLine,
	}))

	edges, err := s.EdgesWithUnresolvedTargetContext(ctx)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, unresolved, edges[0].To)
	require.Nil(t, graph_testutil.Node(t, ctx, s, unresolved))
}

func TestNodeWriteRegistersScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	scopeID, err := scope.BuildScopeID("ws", "repo", "services/api")
	require.NoError(t, err)
	value := scope.CodeScope{ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "services/api", IdentityVersion: scope.IdentityVersion}
	ctx := context.Background()
	require.NoError(t, s.AddNodeContext(ctx, canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", ScopeID: value.ScopeID, WorkspaceID: value.WorkspaceID, RepoPrefix: value.RepoPrefix, ProjectID: value.ProjectID})))
	got, found, err := s.GetScopeContext(ctx, value.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, value, got)
}

func TestValidateScopeIntegrityRejectsMissingNodeScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, s.AddNodeContext(ctx, canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})))
	_, err = s.db.ExecContext(ctx, `DELETE FROM code_scopes WHERE scope_id = ?`, scopeID)
	require.NoError(t, err)
	require.ErrorContains(t, s.ValidateScopeIntegrityContext(ctx), `scope "`+scopeID+`" is not registered`)
}

func TestNodeWriteRejectsUnscopedAfterScopedWrite(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, s.AddNodeContext(ctx, canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})))

	err = s.AddNodeContext(ctx, &basetypes.Node{ID: "unscoped", Kind: basetypes.KindFunction, WorkspaceID: "ws"})
	require.ErrorContains(t, err, "scope ID is required")
}

func TestNodeWriteRejectsMismatchedCanonicalScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	id := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		StartLine: 1, StartCol: 1, ScopeID: "other-scope", IsResolved: true,
	}.ToNodeID()

	err = s.AddNodeContext(ctx, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})
	require.ErrorIs(t, err, graph_store.ErrNodeIdentityScope)
}
