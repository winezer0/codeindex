package queryserv

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestNodeQueriesRequireTheRequestedScope(t *testing.T) {
	service, scopeA, scopeB := newScopedQueryService(t)
	ctx := context.Background()
	hits, err := service.SearchSymbols(ctx, toolscontract.SearchSymbolsRequest{Query: "Handle", ScopeID: scopeA.ScopeID})
	require.NoError(t, err)
	require.Len(t, hits, 1)
	require.Equal(t, queryTestNode(scopeA, "a:handle", basetypes.KindFunction, "Handle").ID, hits[0].Node.ID)
	result, err := service.GetSymbolContext(ctx, toolscontract.SymbolContextRequest{Query: "Handle", ScopeID: scopeB.ScopeID})
	require.NoError(t, err)
	require.Equal(t, queryTestNode(scopeB, "b:handle", basetypes.KindFunction, "Handle").ID, result.Node.ID)
	require.Len(t, result.Callees, 1)
	require.Equal(t, queryTestNode(scopeB, "b:sink", basetypes.KindFunction, "sink").ID, result.Callees[0].ID)
	callees, err := service.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: "Handle", ScopeID: scopeA.ScopeID, Depth: 1})
	require.NoError(t, err)
	require.Len(t, callees.Nodes, 1)
	require.Equal(t, queryTestNode(scopeA, "a:sink", basetypes.KindFunction, "sink").ID, callees.Nodes[0].ID)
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

func TestFileSummaryRequiresScopeForAmbiguousPath(t *testing.T) {
	service, scopeA, scopeB := newScopedQueryService(t)
	ctx := context.Background()
	_, err := service.GetFileSummary(ctx, toolscontract.FileSummaryRequest{FilePath: "main.go"})
	require.ErrorIs(t, err, toolscontract.ErrAmbiguousScope)
	scoped, err := service.GetFileSummary(ctx, toolscontract.FileSummaryRequest{FilePath: "main.go", ScopeID: scopeA.ScopeID})
	require.NoError(t, err)
	require.Len(t, scoped.Imports, 1)
	require.Equal(t, "example/a", scoped.Imports[0].ImportPath)
	other, err := service.GetFileSummary(ctx, toolscontract.FileSummaryRequest{FilePath: "main.go", ScopeID: scopeB.ScopeID})
	require.NoError(t, err)
	require.Len(t, other.Imports, 1)
	require.Equal(t, "example/b", other.Imports[0].ImportPath)
}

func TestFileSummaryCountsImportRelationsAgainstScanBudget(t *testing.T) {
	service, scopeA, _ := newScopedQueryService(t)
	result, err := service.GetFileSummary(context.Background(), toolscontract.FileSummaryRequest{
		FilePath: "main.go", ScopeID: scopeA.ScopeID, Limit: 20, ScanBudget: 1,
	})
	require.NoError(t, err)
	require.True(t, result.Truncated)
	require.Equal(t, toolscontract.TruncationReasonScanBudget, result.TruncationReason)
	require.Empty(t, result.Imports)
	require.Equal(t, 1, result.ScannedEdges)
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
	require.Equal(t, queryTestNode(scopeA, "a:handle", basetypes.KindFunction, "Handle").ID, nodes[0].ID)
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
	aFile := queryTestNode(scopeA, "a:file", basetypes.KindFile, "main.go")
	aHandle := queryTestNode(scopeA, "a:handle", basetypes.KindFunction, "Handle")
	aSink := queryTestNode(scopeA, "a:sink", basetypes.KindFunction, "sink")
	bFile := queryTestNode(scopeB, "b:file", basetypes.KindFile, "main.go")
	bHandle := queryTestNode(scopeB, "b:handle", basetypes.KindFunction, "Handle")
	bSink := queryTestNode(scopeB, "b:sink", basetypes.KindFunction, "sink")
	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{
		aFile, aHandle, aSink, bFile, bHandle, bSink,
	}, []*basetypes.Edge{
		{From: aHandle.ID, To: aSink.ID, Kind: basetypes.EdgeCalls},
		{From: bHandle.ID, To: bSink.ID, Kind: basetypes.EdgeCalls},
	}))
	require.NoError(t, g.ReplaceImportBindingsInScopeContext(ctx, scopeA, "main.go", []graph_store.ImportBinding{{
		FilePath: "main.go", Language: basetypes.LanguageGo, ImportSiteID: "a-import", ImportPath: "example/a", LocalName: "a", BindingKind: basetypes.ImportBindingKindPackage, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}}))
	require.NoError(t, g.ReplaceImportBindingsInScopeContext(ctx, scopeB, "main.go", []graph_store.ImportBinding{{
		FilePath: "main.go", Language: basetypes.LanguageGo, ImportSiteID: "b-import", ImportPath: "example/b", LocalName: "b", BindingKind: basetypes.ImportBindingKindPackage, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}}))
	service, err := NewService(g)
	require.NoError(t, err)
	return service, scopeA, scopeB
}
func queryTestScope(workspaceSuffix string) scope.CodeScope {
	workspaceID := "workspace-" + workspaceSuffix
	scopeID, err := scope.BuildScopeID(workspaceID, "same", ".")
	if err != nil {
		panic(err)
	}
	return scope.CodeScope{WorkspaceID: workspaceID, RepoPrefix: "same", ProjectID: ".", ScopeID: scopeID}
}
func queryTestNode(codeScope scope.CodeScope, id string, kind basetypes.NodeKind, name string) *basetypes.Node {
	filePath := "main.go"
	if kind == basetypes.KindFile {
		filePath = name
	}
	node := &basetypes.Node{
		ID: id, Kind: kind, Name: name, QualName: name, FilePath: filePath, Language: basetypes.LanguageGo,
		RepoPrefix: codeScope.RepoPrefix, WorkspaceID: codeScope.WorkspaceID,
		ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
	}
	node.InitNodeID()
	return node
}
