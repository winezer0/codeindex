package calltarget

import (
	"context"
	"github.com/winezer0/parser/tsemitter"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestBuildReachabilityIndexExpandsLocalModule verifies that local namespace modules make their directories visible to importers.
func TestBuildReachabilityIndexExpandsLocalModule(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "caller", Kind: basetypes.KindFile, FilePath: "src/main.cs"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "member", Kind: basetypes.KindFile, FilePath: "common/member.cs"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "common-module", Kind: basetypes.KindModule, PkgName: "common", ModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved})
	persistResolverTestImport(t, store, resolverTestImport{filePath: "src/main.cs", language: basetypes.LanguageCSharp, importPath: "common", localName: "common", bindingKind: basetypes.ImportBindingKindNamespace, moduleClass: basetypes.ModuleLocalProject})
	ctx := mustBuildResolverContext(t, context.Background(), store)
	_, reachable := ctx.reachableDirsByFile["src/main.cs"]["common"]
	assert.True(t, reachable)
}

// TestBuildReachabilityIndexExpandsLocalMissModule 验证本地未命中模块仍提供目录可达性，入参为测试上下文，返回值为空�?
func TestBuildReachabilityIndexExpandsLocalMissModule(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "caller", Kind: basetypes.KindFile, FilePath: "src/main.cs"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "member", Kind: basetypes.KindFile, FilePath: "common/member.cs"})
	module := basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "common", PkgName: "common", ImportType: basetypes.ImportTypePackage, IsResolved: true,
	}
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: module.InitToNodeID(), Kind: basetypes.KindModule, PkgName: "common", ResolutionState: basetypes.ResolutionMissing})
	persistResolverTestImport(t, store, resolverTestImport{filePath: "src/main.cs", language: basetypes.LanguageCSharp, importPath: "common", localName: "common", bindingKind: basetypes.ImportBindingKindNamespace, moduleClass: basetypes.ModuleLocalProject})
	ctx := mustBuildResolverContext(t, context.Background(), store)
	_, reachable := ctx.reachableDirsByFile["src/main.cs"]["common"]
	assert.True(t, reachable)
}

// TestBuildReachabilityIndexNormalizesImportedDirectory verifies that imported directory keys use forward slashes uniformly across platforms.
func TestBuildReachabilityIndexNormalizesImportedDirectory(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "caller", Kind: basetypes.KindFile, FilePath: "cmd/main.go"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "service", Kind: basetypes.KindFile, FilePath: "internal/service/service.go"})
	persistResolverTestImport(t, store, resolverTestImport{filePath: "cmd/main.go", language: basetypes.LanguageGo, importPath: "internal/service", localName: "service", bindingKind: basetypes.ImportBindingKindPackage, moduleClass: basetypes.ModuleLocalProject})
	ctx := mustBuildResolverContext(t, context.Background(), store)
	_, reachable := ctx.reachableDirsByFile["cmd/main.go"]["internal/service"]
	assert.True(t, reachable)
}

// TestBuildResolverContextOrdersCandidates verifies resolver selection does not depend on insertion order.
func TestBuildResolverContextOrdersCandidates(t *testing.T) {
	store := graph_memory.New()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			{ID: "candidate-c", Kind: basetypes.KindFunction, Name: "Run", FilePath: "pkg/c.go"},
			{ID: "candidate-a", Kind: basetypes.KindFunction, Name: "Run", FilePath: "pkg/a.go"},
			{ID: "candidate-b", Kind: basetypes.KindFunction, Name: "Run", FilePath: "pkg/b.go"},
			{ID: "file-z", Kind: basetypes.KindFile, FilePath: "pkg/shared.go"},
			{ID: "file-a", Kind: basetypes.KindFile, FilePath: "pkg/shared.go"},
		},
		nil,
	)
	ctx := mustBuildResolverContext(t, context.Background(), store)
	got := make([]string, 0, len(ctx.nodesByName["Run"]))
	for _, node := range ctx.nodesByName["Run"] {
		got = append(got, node.ID)
	}
	if want := []string{"candidate-a", "candidate-b", "candidate-c"}; !slicesEqual(got, want) {
		t.Fatalf("candidate order = %v, want %v", got, want)
	}
	if got := ctx.fileByPath["pkg/shared.go"].ID; got != "file-a" {
		t.Fatalf("duplicate file selection = %q, want file-a", got)
	}
}
func slicesEqual(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// TestBuildReachabilityIndexRecordsImportedSymbolAlias verifies that imported symbol aliases can restore original names.
func TestBuildReachabilityIndexRecordsImportedSymbolAlias(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "main-file", Kind: basetypes.KindFile, FilePath: "main.ts"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "service-file", Kind: basetypes.KindFile, FilePath: "service.ts", UnitID: "service-unit"})
	importEdge := &basetypes.Edge{
		From: "main-file",
		Kind: basetypes.EdgeCalls, SourceFile: "main.ts", Alias: "runService", To: "service-file",
		TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal,
		Meta: map[string]any{
			basetypes.MetaImportedName: "execute",
			basetypes.MetaImportPath:   "external-sdk",
		},
	}
	store.AddEdgeContext(context.Background(), importEdge)
	persistResolverTestImport(t, store, resolverTestImport{
		filePath: "main.ts", language: basetypes.LanguageTypeScript,
		importPath: "external-sdk", localName: "runService", importedName: "execute",
		bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleDependency, targetUnitID: "service-unit",
	})
	ctx := mustBuildResolverContext(t, context.Background(), store)
	got, ok := ctx.importedSymbolForEdge(importEdge, "runService")
	assert.True(t, ok)
	assert.Equal(t, "runService", got.localName)
	assert.Equal(t, "execute", got.name)
	assert.Equal(t, "external-sdk", got.importPath)
	assert.Equal(t, "service-file", got.targetFileID)
	_, ok = ctx.importedSymbol("main.ts", "other")
	assert.False(t, ok)
}

// TestImportBindingLookupUsesScopeAndFile verifies that identical file paths in different scopes do not share aliases.
func TestImportBindingLookupUsesScopeAndFile(t *testing.T) {
	store := graph_memory.New()
	first := testResolverImportScope(t, "workspace-a", "repo-a", "project")
	second := testResolverImportScope(t, "workspace-b", "repo-b", "project")
	fileA := canonicalScopedNode(&basetypes.Node{ID: "file-a", Kind: basetypes.KindFile, FilePath: "main.ts", WorkspaceID: first.WorkspaceID, RepoPrefix: first.RepoPrefix, ProjectID: first.ProjectID, ScopeID: first.ScopeID})
	fileB := canonicalScopedNode(&basetypes.Node{ID: "file-b", Kind: basetypes.KindFile, FilePath: "main.ts", WorkspaceID: second.WorkspaceID, RepoPrefix: second.RepoPrefix, ProjectID: second.ProjectID, ScopeID: second.ScopeID})
	store.AddBatchContext(context.Background(), []*basetypes.Node{
		fileA,
		fileB,
	}, nil)
	bindings := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, WorkspaceID: first.WorkspaceID, ScopeID: first.ScopeID, RepoPrefix: first.RepoPrefix, ProjectID: first.ProjectID, FilePath: "main.ts", ImportPath: "pkg/a", LocalName: "shared", ImportedName: "shared", ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, ImportSiteID: "first-import"},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, WorkspaceID: second.WorkspaceID, ScopeID: second.ScopeID, RepoPrefix: second.RepoPrefix, ProjectID: second.ProjectID, FilePath: "main.ts", ImportPath: "pkg/b", LocalName: "shared", ImportedName: "shared", ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, ImportSiteID: "second-import"},
	}
	if err := store.ReplaceImportBindingsInScopeContext(context.Background(), first, "main.ts", bindings[:1]); err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceImportBindingsInScopeContext(context.Background(), second, "main.ts", bindings[1:]); err != nil {
		t.Fatal(err)
	}
	ctx := mustBuildResolverContext(t, context.Background(), store)
	firstEdge := &basetypes.Edge{From: fileA.ID, SourceFile: "main.ts"}
	secondEdge := &basetypes.Edge{From: fileB.ID, SourceFile: "main.ts"}
	got, ok := ctx.importedSymbolForEdge(firstEdge, "shared")
	assert.True(t, ok)
	assert.Equal(t, "pkg/a", got.importPath)
	got, ok = ctx.importedSymbolForEdge(secondEdge, "shared")
	assert.True(t, ok)
	assert.Equal(t, "pkg/b", got.importPath)
}

// TestPersistedImportBindingsPreferUserConfiguration verifies first-write selection follows storage priority.
func TestPersistedImportBindingsPreferUserConfiguration(t *testing.T) {
	ctx := &ResolverContext{importAliasesByFile: make(map[importBindingFileKey]map[string]importedSymbol)}
	user := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, ScopeID: "scope", FilePath: "main.ts", ImportPath: "pkg/configured", LocalName: "shared", ImportedName: "shared", ResolutionSource: basetypes.ImportBindingSourceUserConfig}
	parser := user
	parser.ImportPath = "pkg/parser"
	parser.ResolutionSource = basetypes.ImportBindingSourceParserHeuristic
	ctx.addPersistedImportBindings([]graph_store.ImportBinding{user, parser})
	got, ok := ctx.importAliasesByFile[importBindingFileKey{scopeID: "scope", filePath: "main.ts"}]["shared"]
	assert.True(t, ok)
	assert.Equal(t, "pkg/configured", got.importPath)
}

func TestImportedSymbolForEdgeUsesNearestVisibleBinding(t *testing.T) {
	key := importBindingFileKey{scopeID: "scope", filePath: "main.ts"}
	ctx := &ResolverContext{bindingsByFile: make(map[importBindingFileKey][]graph_store.ImportBinding), bindingsByLocal: make(map[importBindingFileKey]map[string][]graph_store.ImportBinding), importAliasesByFile: make(map[importBindingFileKey]map[string]importedSymbol)}
	ctx.addPersistedImportBindings([]graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, ScopeID: "scope", FilePath: "main.ts", ImportPath: "pkg/first", LocalName: "shared", ImportedName: "first", StartLine: 2},
		{BindingKind: basetypes.ImportBindingKindNamed, ScopeID: "scope", FilePath: "main.ts", ImportPath: "pkg/second", LocalName: "shared", ImportedName: "second", StartLine: 8},
	})
	edge := &basetypes.Edge{SourceFile: "main.ts", Line: 6}
	ctx.importAliasesByFile[key] = map[string]importedSymbol{"shared": {importPath: "wrong"}}
	got, ok := ctx.importedSymbolForEdge(edge, "shared")
	assert.True(t, ok)
	assert.Equal(t, "pkg/first", got.importPath)
	edge.Line = 10
	got, ok = ctx.importedSymbolForEdge(edge, "shared")
	assert.True(t, ok)
	assert.Equal(t, "pkg/second", got.importPath)
}

func TestImportedSymbolForEdgeUsesNearestVisibleColumn(t *testing.T) {
	ctx := &ResolverContext{bindingsByFile: make(map[importBindingFileKey][]graph_store.ImportBinding), bindingsByLocal: make(map[importBindingFileKey]map[string][]graph_store.ImportBinding), importAliasesByFile: make(map[importBindingFileKey]map[string]importedSymbol)}
	ctx.addPersistedImportBindings([]graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, FilePath: "main.ts", ImportPath: "pkg/first", LocalName: "shared", ImportedName: "first", StartLine: 2, StartCol: 3},
		{BindingKind: basetypes.ImportBindingKindNamed, FilePath: "main.ts", ImportPath: "pkg/second", LocalName: "shared", ImportedName: "second", StartLine: 2, StartCol: 12},
	})
	edge := &basetypes.Edge{SourceFile: "main.ts", Line: 2, SourceCol: 8}
	got, ok := ctx.importedSymbolForEdge(edge, "shared")
	assert.True(t, ok)
	assert.Equal(t, "pkg/first", got.importPath)
	edge.SourceCol = 20
	got, ok = ctx.importedSymbolForEdge(edge, "shared")
	assert.True(t, ok)
	assert.Equal(t, "pkg/second", got.importPath)
}
func testResolverImportScope(t *testing.T, workspaceID, repoPrefix, projectID string) scope.CodeScope {
	t.Helper()
	scopeID, err := scope.BuildScopeID(workspaceID, repoPrefix, projectID)
	if err != nil {
		t.Fatal(err)
	}
	return scope.CodeScope{WorkspaceID: workspaceID, RepoPrefix: repoPrefix, ProjectID: projectID, ScopeID: scopeID}
}

// TestResolverCanonicalizesMixedSeparators verifies that import and type indexes use one logical path key.
func TestResolverCanonicalizesMixedSeparators(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "service-file", Kind: basetypes.KindFile, FilePath: `pkg\service.ts`, UnitID: "service-unit"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "widget", Kind: basetypes.KindType, Name: "Widget", FilePath: `pkg\service.ts`, UnitID: "service-unit"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: `src\main.ts`})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: "caller", To: "service-file", Kind: basetypes.EdgeCalls, SourceFile: "src/main.ts",
		TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "Widget",
		Meta: map[string]any{basetypes.MetaImportedName: "Widget", basetypes.MetaImportPath: "pkg"},
	})
	call := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Root: nil, FilePath: `src\main.ts`, FileID: "", Language: "", Result: nil}).Edge(tsemitter.EdgeSpec{From: "caller", To: basetypes.ToNode{
		NodeKind: basetypes.KindType, Name: "Widget", Language: basetypes.LanguageTypeScript,
	}, Kind: basetypes.EdgeInstantiates, Line: 3})
	store.AddEdgeContext(context.Background(), call)
	persistResolverTestImport(t, store, resolverTestImport{
		filePath: `src\main.ts`, language: basetypes.LanguageTypeScript,
		importPath: "pkg", localName: "Widget", importedName: "Widget",
		bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleLocalProject, targetUnitID: "service-unit",
	})
	ctx := mustBuildResolverContext(t, context.Background(), store)
	if !mustResolveEdge(t, New(store), ctx, call) {
		t.Fatal("expected mixed-separator constructor import to resolve")
	}
	if call.To != "widget" {
		t.Fatalf("constructor target = %q, want widget", call.To)
	}
}

func TestResolveExactExternalTypeReference(t *testing.T) {
	store := graph_memory.New()
	codeScope := testResolverImportScope(t, "workspace", "repo", ".")
	caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "main", FilePath: "main.go", Language: basetypes.LanguageGo, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID}
	caller.InitNodeID()
	target := &basetypes.Node{Kind: basetypes.KindType, Name: "Context", PkgName: "github.com/gin-gonic/gin", Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID}
	target.InitNodeID()
	store.AddNodeContext(context.Background(), caller)
	store.AddNodeContext(context.Background(), target)
	edge := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{FilePath: "main.go", Language: basetypes.LanguageGo}).Edge(tsemitter.EdgeSpec{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Context", PkgName: "github.com/gin-gonic/gin", Language: basetypes.LanguageGo}, Kind: basetypes.EdgeTypedAs, Line: 3})
	store.AddEdgeContext(context.Background(), edge)
	persistResolverTestImport(t, store, resolverTestImport{filePath: "main.go", language: basetypes.LanguageGo, importPath: "github.com/gin-gonic/gin", localName: "gin", importedName: "gin", bindingKind: basetypes.ImportBindingKindPackage, moduleClass: basetypes.ModuleDependency})
	result, err := New(store).ResolveAllResult(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Resolved == 0 {
		t.Fatal("expected the full resolver to link the external type reference")
	}
	resolvedEdge := findEdge(store, caller.ID, target.ID, basetypes.EdgeTypedAs)
	if resolvedEdge == nil || resolvedEdge.ResolutionState != basetypes.ResolutionExternal {
		t.Fatalf("resolved edge = %#v", resolvedEdge)
	}
}
