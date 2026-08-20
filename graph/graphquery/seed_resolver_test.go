package graphquery

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestSeedResolverResolvesExactQualifiedMethod(t *testing.T) {
	graph := graph_memory.New()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	graph.AddNodeContext(context.Background(), method)

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		QualName: "database/sql.DB.QueryContext",
	}, SeedResolvePolicy{})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, 1.0, candidates[0].Score)
}

func TestSeedResolverUsesImportAliasForCallExpression(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	graph.AddNodeContext(context.Background(), method)
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", ProjectID: "app", FilePath: "handler.go", ImportPath: "database/sql", LocalName: "sql",
	}}))

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "sql.DB.QueryContext", ContextNodeID: "handler", FilePath: "handler.go",
	}, SeedResolvePolicy{AllowFuzzy: true})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreImport, candidates[0].Score)
}

func TestSeedResolverUsesTypedReceiverWithoutGlobalNameMatch(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	typeNode := &basetypes.Node{ID: "sql-db-type", Kind: basetypes.KindType, Name: "DB", PkgName: "database/sql", WorkspaceID: seedScope().WorkspaceID, RepositoryID: seedScope().RepositoryID, ScopeID: seedScope().ScopeID, RepoPrefix: "repo", ProjectID: "app", Language: basetypes.LanguageGo, Source: basetypes.SourceStd}
	local := &basetypes.Node{ID: "db-local", Kind: basetypes.KindLocal, Name: "db", FilePath: "handler.go", StartLine: 10, WorkspaceID: seedScope().WorkspaceID, RepositoryID: seedScope().RepositoryID, ScopeID: seedScope().ScopeID, RepoPrefix: "repo", ProjectID: "app", Language: basetypes.LanguageGo}
	graph.AddNodeContext(context.Background(), method)
	graph.AddNodeContext(context.Background(), typeNode)
	graph.AddNodeContext(context.Background(), local)
	graph.AddEdgeContext(context.Background(), seedCallEdge("handler", method.ID, "handler.go", ""))
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: local.ID, To: "handler", Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: local.ID, To: typeNode.ID, Kind: basetypes.EdgeTypedAs})

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: "handler", FilePath: "handler.go", Line: 20,
	}, SeedResolvePolicy{})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreReceiver, candidates[0].Score)
}

func TestSeedResolverRejectsLocalNameAsSQLMethod(t *testing.T) {
	graph := newSeedContextGraph()
	stdlib := seedMethod("stdlib-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	localMethod := seedMethod("local-query", "app.DB.QueryContext", "app", "DB", basetypes.SourceLocal)
	graph.AddNodeContext(context.Background(), stdlib)
	graph.AddNodeContext(context.Background(), localMethod)
	graph.AddEdgeContext(context.Background(), seedCallEdge("handler", localMethod.ID, "handler.go", ""))

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "local.QueryContext", ContextNodeID: "handler", FilePath: "handler.go", Line: 20,
	}, SeedResolvePolicy{AllowFuzzy: true})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, localMethod.ID, candidates[0].Node.ID)
	require.NotEqual(t, stdlib.ID, candidates[0].Node.ID)
}

func TestSeedResolverResolvesCanonicalUnresolvedCallWithCallerImport(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	graph.AddNodeContext(context.Background(), method)
	unresolved := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "QueryContext", Method: "QueryContext", Language: basetypes.LanguageGo,
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: unresolved.ToNodeID(), Kind: basetypes.EdgeCalls})
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", ProjectID: "app", FilePath: "handler.go", ImportPath: "database/sql", LocalName: "db",
	}}))

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		NodeID: unresolved.ToNodeID(), Text: "db.QueryContext", ContextNodeID: "handler", FilePath: "handler.go",
	}, SeedResolvePolicy{})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreImport, candidates[0].Score)
}

func TestSeedResolverHonorsScoreThresholdAndCandidateLimit(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), seedMethod("query-a", "app.QueryContextA", "app", "", basetypes.SourceLocal))
	graph.AddNodeContext(context.Background(), seedMethod("query-b", "app.QueryContextB", "app", "", basetypes.SourceLocal))
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		node.Name = "QueryContext"
		graph.AddNodeContext(context.Background(), node)
	}

	resolver := NewSeedResolver(graph)
	filtered, err := resolver.Resolve(context.Background(), SeedQuery{Text: "QueryContext"}, SeedResolvePolicy{
		AllowFuzzy: true, MinScore: 0.4,
	})
	require.NoError(t, err)
	require.Empty(t, filtered)

	limited, err := resolver.Resolve(context.Background(), SeedQuery{Text: "QueryContext"}, SeedResolvePolicy{
		AllowFuzzy: true, MinScore: seedScoreName, MaxCandidates: 1,
	})
	require.NoError(t, err)
	require.Len(t, limited, 1)
	require.Equal(t, "query-a", limited[0].Node.ID)
}

func TestSeedResolverUsesFactoryReturnReceiver(t *testing.T) {
	graph := newSeedContextGraph()
	open := &basetypes.Node{ID: "sql-open", Kind: basetypes.KindFunction, Name: "Open", PkgName: "database/sql", WorkspaceID: seedScope().WorkspaceID, RepositoryID: seedScope().RepositoryID, ScopeID: seedScope().ScopeID, RepoPrefix: "repo", ProjectID: "app", Language: basetypes.LanguageGo, Source: basetypes.SourceStd}
	local := &basetypes.Node{ID: "db-local", Kind: basetypes.KindLocal, Name: "db", FilePath: "handler.go", StartLine: 10, WorkspaceID: seedScope().WorkspaceID, RepositoryID: seedScope().RepositoryID, ScopeID: seedScope().ScopeID, RepoPrefix: "repo", ProjectID: "app", Language: basetypes.LanguageGo}
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	graph.AddNodeContext(context.Background(), open)
	graph.AddNodeContext(context.Background(), local)
	graph.AddNodeContext(context.Background(), method)
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: open.ID, To: local.ID, Kind: basetypes.EdgeReturnsTo})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: local.ID, To: "handler", Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), seedCallEdge("handler", method.ID, "handler.go", ""))

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: "handler", FilePath: "handler.go", Line: 20,
	}, SeedResolvePolicy{})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreReceiver, candidates[0].Score)
}

func TestSeedResolverUsesPackageNameImportFallback(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "sql", "DB", basetypes.SourceStd)
	method.QualName = "sql.DB.QueryContext"
	graph.AddNodeContext(context.Background(), method)
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", ProjectID: "app", FilePath: "handler.go", ImportPath: "database/sql", LocalName: "sql",
	}}))

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "sql.DB.QueryContext", FilePath: "handler.go", WorkspaceID: seedScope().WorkspaceID, RepositoryID: seedScope().RepositoryID, RepoPrefix: "repo", ProjectID: "app", ScopeID: seedScope().ScopeID,
	}, SeedResolvePolicy{AllowFuzzy: true})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreType, candidates[0].Score)
}

func TestSeedResolverRecordsMultipleEvidenceReasons(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	graph.AddNodeContext(context.Background(), method)
	graph.AddEdgeContext(context.Background(), seedCallEdge("handler", method.ID, "handler.go", basetypes.OriginASTResolved))

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		NodeID: method.ID, Text: "database/sql.DB.QueryContext", ContextNodeID: "handler", FilePath: "handler.go",
	}, SeedResolvePolicy{})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Contains(t, candidates[0].Evidence, "resolved caller call edge")
}

func TestSeedResolverFiltersExactCallSiteAfterContextResolution(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	graph.AddNodeContext(context.Background(), method)
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: method.ID, Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 31})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: method.ID, Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 44})
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", ProjectID: "app", FilePath: "handler.go", ImportPath: "database/sql", LocalName: "db",
	}}))

	resolver := NewSeedResolver(graph)
	candidates, err := resolver.Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: "handler", FilePath: "handler.go", Line: 31,
		ExactFilePath: "handler.go", ExactLine: 31,
	}, SeedResolvePolicy{})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)

	candidates, err = resolver.Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: "handler", FilePath: "handler.go", Line: 31,
		ExactFilePath: "handler.go", ExactLine: 32,
	}, SeedResolvePolicy{})
	require.NoError(t, err)
	require.Empty(t, candidates)
}

func TestSeedResolverFiltersExactDefinitionLocation(t *testing.T) {
	graph := graph_memory.New()
	first := &basetypes.Node{ID: "first", Kind: basetypes.KindFunction, Name: "Run", QualName: "app.Run", FilePath: "pkg/first.go", StartLine: 10, EndLine: 18, Language: basetypes.LanguageGo}
	second := &basetypes.Node{ID: "second", Kind: basetypes.KindFunction, Name: "Run", QualName: "other.Run", FilePath: "pkg/second.go", StartLine: 10, EndLine: 18, Language: basetypes.LanguageGo}
	graph.AddNodeContext(context.Background(), first)
	graph.AddNodeContext(context.Background(), second)

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "Run", ExactFilePath: "pkg/first.go", ExactLine: 10, ExactEndLine: 18, ExactSymbol: "app.Run",
	}, SeedResolvePolicy{AllowFuzzy: true})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, first.ID, candidates[0].Node.ID)
}

func TestSeedResolverKeepsContextFieldsIndependentFromExactLocation(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	graph.AddNodeContext(context.Background(), method)
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", ProjectID: "app", FilePath: "handler.go", ImportPath: "database/sql", LocalName: "db",
	}}))

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: "handler", FilePath: "handler.go", Line: 31,
	}, SeedResolvePolicy{AllowFuzzy: true})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
}

func TestSeedResolverParsesLegacyAndCanonicalUnresolvedNames(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "legacy", text: "UNRS::method::QueryContext", want: "QueryContext"},
		{name: "canonical", text: basetypes.UnresolvedNodePrefix + "[method]::[QueryContext]::[]::[-1]::[-1]", want: "QueryContext"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, normalizeSeedText(test.text))
		})
	}
}

func newSeedContextGraph() *graph_memory.Graph {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "handler", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "handler.go",
		WorkspaceID: seedScope().WorkspaceID, RepositoryID: seedScope().RepositoryID, ProjectID: "app", RepoPrefix: "repo", ScopeID: seedScope().ScopeID, Language: basetypes.LanguageGo,
	})
	return graph
}

func seedMethod(id, qualName, pkgName, typeName, source string) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: "QueryContext", QualName: qualName,
		PkgName: pkgName, TypeName: typeName, Language: basetypes.LanguageGo, Source: source,
		WorkspaceID: seedScope().WorkspaceID, RepositoryID: seedScope().RepositoryID, ProjectID: "app", RepoPrefix: "repo", ScopeID: seedScope().ScopeID,
	}
}

func seedScope() scope.CodeScope {
	scopeID, err := scope.BuildScopeID("seed-workspace", "seed-repository", "app")
	if err != nil {
		panic(err)
	}
	return scope.CodeScope{WorkspaceID: "seed-workspace", RepositoryID: "seed-repository", RepoPrefix: "repo", ProjectID: "app", ScopeID: scopeID}
}

func seedCallEdge(from, to, filePath, origin string) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, SourceFile: filePath, Origin: origin}
}
