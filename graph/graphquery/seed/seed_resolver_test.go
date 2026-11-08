package seed

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
)

func TestMarkExactDeclarationAliases(t *testing.T) {
	local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Name: "result", FilePath: "main.py", Language: basetypes.LanguagePython, ScopeID: "scope", StartLine: 8, StartCol: 5}
	variable := *local
	variable.ID = "variable"
	variable.Kind = basetypes.KindVariable
	candidates := []SeedCandidate{{Node: local, Exact: true}, {Node: &variable, Exact: true}}
	markExactDeclarationAliases(candidates)
	require.True(t, candidates[0].IdentityConstrained)
	require.True(t, candidates[1].IdentityConstrained)

	otherLocation := *local
	otherLocation.ID = "other-location"
	otherLocation.StartLine++
	separate := []SeedCandidate{{Node: local, Exact: true}, {Node: &otherLocation, Exact: true}}
	markExactDeclarationAliases(separate)
	require.False(t, separate[0].IdentityConstrained)
	require.False(t, separate[1].IdentityConstrained)
	fuzzy := []SeedCandidate{{Node: local}, {Node: &variable}}
	markExactDeclarationAliases(fuzzy)
	require.False(t, fuzzy[0].IdentityConstrained)
	require.False(t, fuzzy[1].IdentityConstrained)
}

func TestSeedScopeMatchesDoesNotTreatEmptyScopeAsWildcard(t *testing.T) {
	scoped := &basetypes.Node{
		Language: "go", WorkspaceID: "workspace", RepoPrefix: "repo",
		ProjectID: ".", ScopeID: "scope-a",
	}
	unscoped := &basetypes.Node{Language: "go"}
	require.False(t, seedScopeMatches(unscoped, SeedQuery{ScopeID: scoped.ScopeID}, nil))
	require.False(t, seedScopeMatches(unscoped, SeedQuery{}, scoped))
}

func TestSeedResolverResolvesExactQualifiedMethod(t *testing.T) {
	graph := graph_memory.New()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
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
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	graph.AddNodeContext(context.Background(), method)
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{seedTestImportBinding("handler.go", "sql", "sql", "")}))
	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "sql.DB.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go",
	}, SeedResolvePolicy{AllowFuzzy: true})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreImport, candidates[0].Score)
}
func TestSeedResolverUsesTypedReceiverWithoutGlobalNameMatch(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	typeNode := canonicalSeedNode(&basetypes.Node{ID: "sql-db-type", Kind: basetypes.KindType, Name: "DB", PkgName: "database/sql", WorkspaceID: seedScope().WorkspaceID, ScopeID: seedScope().ScopeID, RepoPrefix: "repo", ProjectID: "app", Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal})
	local := canonicalSeedNode(&basetypes.Node{ID: "db-local", Kind: basetypes.KindLocal, Name: "db", FilePath: "handler.go", StartLine: 10, WorkspaceID: seedScope().WorkspaceID, ScopeID: seedScope().ScopeID, RepoPrefix: "repo", ProjectID: "app", Language: basetypes.LanguageGo})
	graph.AddNodeContext(context.Background(), method)
	graph.AddNodeContext(context.Background(), typeNode)
	graph.AddNodeContext(context.Background(), local)
	graph.AddEdgeContext(context.Background(), seedCallEdge(seedHandlerID(), method.ID, "handler.go", ""))
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: local.ID, To: seedHandlerID(), Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: local.ID, To: typeNode.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{
		basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation,
	}})
	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go", Line: 20,
	}, SeedResolvePolicy{})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreReceiver, candidates[0].Score)
}
func TestSeedResolverRejectsLocalNameAsSQLMethod(t *testing.T) {
	graph := newSeedContextGraph()
	stdlib := seedMethod("stdlib-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	localMethod := seedMethod("local-query", "app.DB.QueryContext", "app", "DB", basetypes.ModuleLocalProject)
	graph.AddNodeContext(context.Background(), stdlib)
	graph.AddNodeContext(context.Background(), localMethod)
	graph.AddEdgeContext(context.Background(), seedCallEdge(seedHandlerID(), localMethod.ID, "handler.go", ""))
	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "local.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go", Line: 20,
	}, SeedResolvePolicy{AllowFuzzy: true})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, localMethod.ID, candidates[0].Node.ID)
	require.NotEqual(t, stdlib.ID, candidates[0].Node.ID)
}
func TestSeedResolverResolvesCanonicalUnresolvedCallWithCallerImport(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	graph.AddNodeContext(context.Background(), method)
	unresolved := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "QueryContext", Method: "QueryContext", Language: basetypes.LanguageGo,
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: seedHandlerID(), To: unresolved.ToNodeID(), Kind: basetypes.EdgeCalls})
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{seedTestImportBinding("handler.go", "db", "db", "")}))
	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		NodeID: unresolved.ToNodeID(), Text: "db.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go",
	}, SeedResolvePolicy{})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreImport, candidates[0].Score)
}
func TestSeedResolverHonorsScoreThresholdAndCandidateLimit(t *testing.T) {
	graph := graph_memory.New()
	queryA := seedMethod("query-a", "app.QueryContextA", "app", "", basetypes.ModuleLocalProject)
	queryB := seedMethod("query-b", "app.QueryContextB", "app", "", basetypes.ModuleLocalProject)
	graph.AddNodeContext(context.Background(), queryA)
	graph.AddNodeContext(context.Background(), queryB)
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
	require.Equal(t, queryA.ID, limited[0].Node.ID)
}
func TestSeedResolverUsesFactoryReturnReceiver(t *testing.T) {
	graph := newSeedContextGraph()
	open := canonicalSeedNode(&basetypes.Node{ID: "sql-open", Kind: basetypes.KindFunction, Name: "Open", PkgName: "database/sql", WorkspaceID: seedScope().WorkspaceID, ScopeID: seedScope().ScopeID, RepoPrefix: "repo", ProjectID: "app", Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal})
	local := canonicalSeedNode(&basetypes.Node{ID: "db-local", Kind: basetypes.KindLocal, Name: "db", FilePath: "handler.go", StartLine: 10, WorkspaceID: seedScope().WorkspaceID, ScopeID: seedScope().ScopeID, RepoPrefix: "repo", ProjectID: "app", Language: basetypes.LanguageGo})
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	graph.AddNodeContext(context.Background(), open)
	graph.AddNodeContext(context.Background(), local)
	graph.AddNodeContext(context.Background(), method)
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: open.ID, To: local.ID, Kind: basetypes.EdgeReturnsTo})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: local.ID, To: seedHandlerID(), Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), seedCallEdge(seedHandlerID(), method.ID, "handler.go", ""))
	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go", Line: 20,
	}, SeedResolvePolicy{})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreReceiver, candidates[0].Score)
}
func TestSeedResolverUsesDeclaredPackageName(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "sql", "DB", basetypes.ModuleStandardLibrary)
	method.QualName = "sql.DB.QueryContext"
	method.InitNodeID()
	graph.AddNodeContext(context.Background(), method)
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{seedTestImportBinding("handler.go", "sql", "", "sql")}))
	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "sql.DB.QueryContext", FilePath: "handler.go", WorkspaceID: seedScope().WorkspaceID, RepoPrefix: "repo", ProjectID: "app", ScopeID: seedScope().ScopeID,
	}, SeedResolvePolicy{AllowFuzzy: true})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	require.Equal(t, seedScoreType, candidates[0].Score)
}
func TestSeedResolverRecordsMultipleEvidenceReasons(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	graph.AddNodeContext(context.Background(), method)
	graph.AddEdgeContext(context.Background(), seedCallEdge(seedHandlerID(), method.ID, "handler.go", basetypes.OriginASTResolved))
	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		NodeID: method.ID, Text: "database/sql.DB.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go",
	}, SeedResolvePolicy{})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Contains(t, candidates[0].Evidence, "resolved caller call edge")
}
func TestSeedResolverFiltersExactCallSiteAfterContextResolution(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	graph.AddNodeContext(context.Background(), method)
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: seedHandlerID(), To: method.ID, Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 31})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: seedHandlerID(), To: method.ID, Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 44})
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{seedTestImportBinding("handler.go", "db", "db", "")}))
	resolver := NewSeedResolver(graph)
	candidates, err := resolver.Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go", Line: 31,
		ExactFilePath: "handler.go", ExactLine: 31,
	}, SeedResolvePolicy{})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
	candidates, err = resolver.Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go", Line: 31,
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
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	graph.AddNodeContext(context.Background(), method)
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{seedTestImportBinding("handler.go", "db", "db", "")}))
	candidates, err := NewSeedResolver(graph).Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go", Line: 31,
	}, SeedResolvePolicy{AllowFuzzy: true})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
}
func TestSeedResolverParsesCanonicalUnresolvedName(t *testing.T) {
	text := basetypes.UnresolvedNodePrefix + "[method]::[QueryContext]::[]::[-1]::[-1]"
	require.Equal(t, "QueryContext", normalizeSeedText(text))
	require.Empty(t, normalizeSeedText("UNRS::method::QueryContext"))
}
func newSeedContextGraph() *graph_memory.Graph {
	graph := graph_memory.New()
	handler := &basetypes.Node{
		ID: "handler", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "handler.go",
		WorkspaceID: seedScope().WorkspaceID, ProjectID: "app", RepoPrefix: "repo", ScopeID: seedScope().ScopeID, Language: basetypes.LanguageGo,
	}
	canonicalSeedNode(handler)
	graph.AddNodeContext(context.Background(), handler)
	return graph
}
func seedMethod(id, qualName, pkgName, typeName string, moduleClass basetypes.ModuleClass) *basetypes.Node {
	state := basetypes.ResolutionResolved
	if basetypes.IsExternalModuleClass(moduleClass) {
		state = basetypes.ResolutionExternal
	}
	node := &basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: "QueryContext", QualName: qualName,
		PkgName: pkgName, TypeName: typeName, Language: basetypes.LanguageGo, ModuleClass: moduleClass, ResolutionState: state,
		WorkspaceID: seedScope().WorkspaceID, ProjectID: "app", RepoPrefix: "repo", ScopeID: seedScope().ScopeID,
	}
	return canonicalSeedNode(node)
}
func canonicalSeedNode(node *basetypes.Node) *basetypes.Node {
	node.InitNodeID()
	return node
}
func seedHandlerID() string {
	node := &basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Handler", FilePath: "handler.go",
		WorkspaceID: seedScope().WorkspaceID, ProjectID: "app", RepoPrefix: "repo", ScopeID: seedScope().ScopeID,
		Language: basetypes.LanguageGo,
	}
	return canonicalSeedNode(node).ID
}
func seedScope() scope.CodeScope {
	scopeID, err := scope.BuildScopeID("seed-workspace", "repo", "app")
	if err != nil {
		panic(err)
	}
	return scope.CodeScope{WorkspaceID: "seed-workspace", RepoPrefix: "repo", ProjectID: "app", ScopeID: scopeID}
}

func seedTestImportBinding(filePath, localName, importedName, declaredPackageName string) graph_store.ImportBinding {
	return graph_store.ImportBinding{
		BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo,
		RepoPrefix: "repo", ProjectID: "app", FilePath: filePath,
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
		ImportSiteID:     basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, filePath, 0, 0),
		RawImportPath:    "database/sql", ImportPath: "database/sql", LocalName: localName,
		ImportedName: importedName, DeclaredPackageName: declaredPackageName,
		UnitHint: langimports.ImportCodeUnitHint(basetypes.LanguageGo, "database/sql", importedName, basetypes.ImportBindingKindNamed),
	}
}
func seedCallEdge(from, to, filePath, origin string) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, SourceFile: filePath, Origin: origin}
}
