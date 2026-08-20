package graphquery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestSeedQueryBetweenSeedsUsesExactCallSites verifies precise source and sink lookup in one chain.
func TestSeedQueryBetweenSeedsUsesExactCallSites(t *testing.T) {
	graph := graph_memory.New()
	codeScope := seedScope()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "handler.go", WorkspaceID: codeScope.WorkspaceID, RepositoryID: codeScope.RepositoryID, ProjectID: "app", RepoPrefix: "repo", ScopeID: codeScope.ScopeID, Language: basetypes.LanguageGo})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "ReadParam", QualName: "app.ReadParam", WorkspaceID: codeScope.WorkspaceID, RepositoryID: codeScope.RepositoryID, ProjectID: "app", RepoPrefix: "repo", ScopeID: codeScope.ScopeID, Language: basetypes.LanguageGo})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "middle", Kind: basetypes.KindFunction, Name: "BuildQuery", WorkspaceID: codeScope.WorkspaceID, RepositoryID: codeScope.RepositoryID, ProjectID: "app", RepoPrefix: "repo", ScopeID: codeScope.ScopeID, Language: basetypes.LanguageGo})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "sink", Kind: basetypes.KindMethod, Name: "QueryContext", QualName: "database/sql.DB.QueryContext", TypeName: "DB", PkgName: "database/sql", Source: basetypes.SourceStd, WorkspaceID: codeScope.WorkspaceID, RepositoryID: codeScope.RepositoryID, ProjectID: "app", RepoPrefix: "repo", ScopeID: codeScope.ScopeID, Language: basetypes.LanguageGo})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "source", Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 12})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "sink", Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 31})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls, SourceFile: "source.go", Line: 8})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls, SourceFile: "query.go", Line: 18})
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", ProjectID: "app", FilePath: "handler.go", ImportPath: "database/sql", LocalName: "db",
	}}))

	result, err := newContextQueryEngine(graph).QueryBetweenSeeds(context.Background(), []SeedQuery{
		{Text: "ReadParam", ContextNodeID: "handler", FilePath: "handler.go", Line: 12, ExactFilePath: "handler.go", ExactLine: 12, ExactSymbol: "app.ReadParam"},
	}, []SeedQuery{
		{Text: "db.QueryContext", ContextNodeID: "handler", FilePath: "handler.go", Line: 31, ExactFilePath: "handler.go", ExactLine: 31, ExactSymbol: "database/sql.DB.QueryContext"},
	}, Policy{
		AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, AllowFuzzySeeds: true, ReturnMode: ReturnTopPaths,
	})

	require.NoError(t, err)
	require.Len(t, result.Sources, 1)
	require.Len(t, result.Targets, 1)
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"source", "middle", "sink"}, result.Paths[0].Nodes)
}

// TestSeedResolverExactCallSiteRequiresCaller verifies that call-site constraints do not become definition matching.
func TestSeedResolverExactCallSiteRequiresCaller(t *testing.T) {
	graph := graph_memory.New()
	method := &basetypes.Node{ID: "target", Kind: basetypes.KindFunction, Name: "Exec", QualName: "app.Exec", FilePath: "exec.go", StartLine: 3, EndLine: 8, Language: basetypes.LanguageGo}
	graph.AddNodeContext(context.Background(), method)

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		NodeID: method.ID, ExactFilePath: "handler.go", ExactLine: 31,
	}, SeedResolvePolicy{})

	require.NoError(t, err)
	require.Empty(t, candidates)
}

// TestSeedResolverExactLocationRunsBeforeCandidateLimit verifies that filtering precedes MaxCandidates.
func TestSeedResolverExactLocationRunsBeforeCandidateLimit(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "first", Kind: basetypes.KindFunction, Name: "Query", QualName: "pkg.First.Query", FilePath: "first.go", StartLine: 10, Language: basetypes.LanguageGo, Source: basetypes.SourceLocal})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "second", Kind: basetypes.KindFunction, Name: "Query", QualName: "pkg.Second.Query", FilePath: "second.go", StartLine: 20, Language: basetypes.LanguageGo, Source: basetypes.SourceLocal})

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "Query", ExactFilePath: "second.go", ExactLine: 20, ExactSymbol: "pkg.Second.Query",
	}, SeedResolvePolicy{AllowFuzzy: true, MaxCandidates: 1})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, "second", candidates[0].Node.ID)
}

// TestSeedResolverExactDefinitionNormalizesPathAndChecksSymbol verifies definition matching details.
func TestSeedResolverExactDefinitionNormalizesPathAndChecksSymbol(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "run", Kind: basetypes.KindFunction, Name: "Run", QualName: "app.Run", FilePath: "pkg/main.go", StartLine: 10, EndLine: 20, Language: basetypes.LanguageGo, Source: basetypes.SourceLocal})
	resolver := NewSeedResolver(graph)

	candidates, err := resolver.Resolve(context.Background(), SeedQuery{
		Text: "Run", ExactFilePath: `pkg\main.go`, ExactLine: 10, ExactEndLine: 20, ExactSymbol: "app.Run",
	}, SeedResolvePolicy{AllowFuzzy: true})
	require.NoError(t, err)
	require.Len(t, candidates, 1)

	candidates, err = resolver.Resolve(context.Background(), SeedQuery{
		Text: "Run", ExactFilePath: "pkg/main.go", ExactLine: 10, ExactEndLine: 20, ExactSymbol: "other.Run",
	}, SeedResolvePolicy{AllowFuzzy: true})
	require.NoError(t, err)
	require.Empty(t, candidates)
}

// TestSeedResolverExactLocationSupportsCanonicalUnresolvedCalls verifies UNRS targets retain call-site matching.
func TestSeedResolverExactLocationSupportsCanonicalUnresolvedCalls(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.SourceStd)
	graph.AddNodeContext(context.Background(), method)
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "QueryContext", Method: "QueryContext", Language: basetypes.LanguageGo}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: unresolved.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 31})
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", ProjectID: "app", FilePath: "handler.go", ImportPath: "database/sql", LocalName: "db",
	}}))

	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		NodeID: unresolved.ToNodeID(), Text: "db.QueryContext", ContextNodeID: "handler", FilePath: "handler.go", Line: 31,
		ExactFilePath: "handler.go", ExactLine: 31,
	}, SeedResolvePolicy{})

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
}
