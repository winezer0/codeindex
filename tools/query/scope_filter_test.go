package query

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

func TestNodeQueriesRequireTheRequestedScope(t *testing.T) {
	service, scopeA, scopeB := newScopedQueryService(t)
	ctx := context.Background()

	hits, err := service.SearchSymbols(ctx, toolscontract.SearchSymbolsRequest{Query: "Handle", ScopeID: scopeA.ScopeID})
	require.NoError(t, err)
	require.Len(t, hits, 1)
	require.Equal(t, "a:handle", hits[0].Node.ID)

	result, err := service.GetSymbolContext(ctx, toolscontract.SymbolContextRequest{Query: "Handle", ScopeID: scopeB.ScopeID})
	require.NoError(t, err)
	require.Equal(t, "b:handle", result.Node.ID)
	require.Len(t, result.Callees, 1)
	require.Equal(t, "b:sink", result.Callees[0].ID)

	callees, err := service.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: "Handle", ScopeID: scopeA.ScopeID, Depth: 1})
	require.NoError(t, err)
	require.Len(t, callees.Nodes, 1)
	require.Equal(t, "a:sink", callees.Nodes[0].ID)

	summary, err := service.GetFileSummary(ctx, toolscontract.FileSummaryRequest{FilePath: "main.go", ScopeID: scopeA.ScopeID})
	require.NoError(t, err)
	for _, node := range summary.Symbols {
		require.Equal(t, scopeA.ScopeID, node.ScopeID)
	}
}

func TestStatusUsesScopeIDKeysWhenRepoPrefixesCollide(t *testing.T) {
	service, scopeA, scopeB := newScopedQueryService(t)
	status, err := service.CodeindexStatus(context.Background())
	require.NoError(t, err)
	require.Len(t, status.RepoStats, 2)
	require.Contains(t, status.RepoStats, scopeA.ScopeID)
	require.Contains(t, status.RepoStats, scopeB.ScopeID)
	require.Equal(t, scopeA.ScopeID, status.RepoStats[scopeA.ScopeID].ScopeID)
	require.Equal(t, scopeB.ScopeID, status.RepoStats[scopeB.ScopeID].ScopeID)
}

func TestSQLiteNodeQueryUsesCompleteScope(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	defer store.Close()
	scopeA := queryTestScope("repository-a")
	scopeB := queryTestScope("repository-b")
	require.NoError(t, store.RegisterScopeContext(ctx, scopeA))
	require.NoError(t, store.RegisterScopeContext(ctx, scopeB))
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{
		queryTestNode(scopeA, "a:handle", basetypes.KindFunction, "Handle"),
		queryTestNode(scopeB, "b:handle", basetypes.KindFunction, "Handle"),
	}, nil))

	nodes, err := store.QueryNodesContext(ctx, graphStoreNodeQueryForScope(scopeA.ScopeID))
	require.NoError(t, err)
	require.Len(t, nodes, 1)
	require.Equal(t, "a:handle", nodes[0].ID)
}

func graphStoreNodeQueryForScope(scopeID string) graph_store.NodeQuery {
	return graph_store.NodeQuery{ScopeIDs: []string{scopeID}}
}

func newScopedQueryService(t *testing.T) (*Service, scope.CodeScope, scope.CodeScope) {
	t.Helper()
	g := graph_memory.New()
	scopeA := queryTestScope("repository-a")
	scopeB := queryTestScope("repository-b")
	require.NoError(t, g.RegisterScopeContext(context.Background(), scopeA))
	require.NoError(t, g.RegisterScopeContext(context.Background(), scopeB))
	ctx := context.Background()
	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{
		queryTestNode(scopeA, "a:file", basetypes.KindFile, "main.go"),
		queryTestNode(scopeA, "a:handle", basetypes.KindFunction, "Handle"),
		queryTestNode(scopeA, "a:sink", basetypes.KindFunction, "sink"),
		queryTestNode(scopeB, "b:file", basetypes.KindFile, "main.go"),
		queryTestNode(scopeB, "b:handle", basetypes.KindFunction, "Handle"),
		queryTestNode(scopeB, "b:sink", basetypes.KindFunction, "sink"),
	}, []*basetypes.Edge{
		{From: "a:handle", To: "a:sink", Kind: basetypes.EdgeCalls},
		{From: "b:handle", To: "b:sink", Kind: basetypes.EdgeCalls},
	}))
	service, err := NewService(g)
	require.NoError(t, err)
	return service, scopeA, scopeB
}

func queryTestScope(repositoryID string) scope.CodeScope {
	scopeID, err := scope.BuildScopeID("workspace", repositoryID, ".")
	if err != nil {
		panic(err)
	}
	return scope.CodeScope{WorkspaceID: "workspace", RepositoryID: repositoryID, RepoPrefix: "same", ProjectID: ".", ScopeID: scopeID}
}

func queryTestNode(codeScope scope.CodeScope, id string, kind basetypes.NodeKind, name string) *basetypes.Node {
	filePath := "main.go"
	if kind == basetypes.KindFile {
		filePath = name
	}
	return &basetypes.Node{
		ID: id, Kind: kind, Name: name, QualName: name, FilePath: filePath, Language: basetypes.LanguageGo,
		RepoPrefix: codeScope.RepoPrefix, WorkspaceID: codeScope.WorkspaceID, RepositoryID: codeScope.RepositoryID,
		ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
	}
}
