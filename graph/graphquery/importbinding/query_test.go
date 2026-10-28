package importbinding_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
)

// completeTestBindings supplies parser provenance and the explicit empty candidate-array contract.
func completeTestBindings(bindings []graph_store.ImportBinding) []graph_store.ImportBinding {
	for i := range bindings {
		if bindings[i].CandidateUnitIDs == nil {
			bindings[i].CandidateUnitIDs = []string{}
		}
		bindings[i].ResolutionSource = basetypes.ImportBindingSourceParserHeuristic
		bindings[i].ImportSiteID = basetypes.BuildImportSiteID(bindings[i].ResolutionSource, bindings[i].FilePath, bindings[i].StartLine, bindings[i].StartCol)
	}
	return bindings
}

// TestListForFile verifies scope inference, path normalization, and stable bindings.
func TestListForFile(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	scopeID, err := scope.BuildScopeID("w", "r", "p")
	require.NoError(t, err)
	codeScope := scope.CodeScope{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID}
	fileNode := &basetypes.Node{Kind: basetypes.KindFile, Name: "main.go", FilePath: `src\main.go`, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID}
	fileNode.InitNodeID()
	require.NoError(t, reader.AddBatchContext(ctx, []*basetypes.Node{fileNode}, nil))
	binding := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID, FilePath: "src/main.go", RawImportPath: "fmt", ImportPath: "fmt", LocalName: "fmt", ImportedName: "fmt", UnitHint: langimports.ImportCodeUnitHint(basetypes.LanguageGo, "fmt", "fmt", basetypes.ImportBindingKindNamed)}
	second := binding
	second.ImportPath, second.LocalName, second.ImportedName = "bytes", "bytes", "bytes"
	second.RawImportPath = "bytes"
	second.UnitHint = langimports.ImportCodeUnitHint(basetypes.LanguageGo, "bytes", "bytes", basetypes.ImportBindingKindNamed)
	stored := completeTestBindings([]graph_store.ImportBinding{binding, second})
	binding, second = stored[0], stored[1]
	require.NoError(t, reader.ReplaceImportBindingsInScopeContext(ctx, codeScope, "src/main.go", stored))
	result, err := importbinding.ListForFile(ctx, reader, `src\main.go`)
	require.NoError(t, err)
	require.Equal(t, []graph_store.ImportBinding{second, binding}, result)
}

// TestListForFileEmpty verifies an empty path produces no query result.
func TestListForFileEmpty(t *testing.T) {
	result, err := importbinding.ListForFile(context.Background(), graph_memory.New(), " ")
	require.NoError(t, err)
	require.Empty(t, result)
}

// TestListForFileInScope preserves distinct bindings and orders them by source occurrence.
func TestListForFileInScope(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	scopeID, err := scope.BuildScopeID("w", "r", "p")
	require.NoError(t, err)
	codeScope := scope.CodeScope{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID}
	base := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID, FilePath: "src/main.ts", RawImportPath: "pkg", ImportPath: "pkg", UnitHint: langimports.ImportCodeUnitHint(basetypes.LanguageTypeScript, "pkg", "", basetypes.ImportBindingKindNamed), StartLine: 2, StartCol: 8}
	first := base
	first.LocalName, first.ImportedName, first.BindingOrdinal = "localA", "exportedA", 0
	second := base
	second.LocalName, second.ImportedName, second.BindingOrdinal = "localB", "exportedB", 1
	later := base
	later.LocalName, later.ImportedName, later.StartLine = "localC", "exportedC", 5
	stored := completeTestBindings([]graph_store.ImportBinding{later, second, first})
	later, second, first = stored[0], stored[1], stored[2]
	require.NoError(t, reader.ReplaceImportBindingsInScopeContext(ctx, codeScope, "src/main.ts", stored))

	result, err := importbinding.ListForFileInScope(ctx, reader, codeScope, `src\main.ts`)
	require.NoError(t, err)
	require.Equal(t, []graph_store.ImportBinding{first, second, later}, result)
}

// TestImportedUnitQueries verifies binding grouping and scoped unit symbol lookup.
func TestImportedUnitQueries(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	scopeID, err := scope.BuildScopeID("w", "r", "p")
	require.NoError(t, err)
	codeScope := scope.CodeScope{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID}
	bindings := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportPath: "pkg", LocalName: "a", ImportedName: "a", TargetUnitID: "unit", CandidateUnitIDs: []string{"unit"}, ResolutionState: basetypes.ResolutionResolved, StartLine: 1},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportPath: "pkg", LocalName: "b", ImportedName: "b", TargetUnitID: "unit", CandidateUnitIDs: []string{"unit"}, ResolutionState: basetypes.ResolutionResolved, StartLine: 2},
	}
	bindings = completeTestBindings(bindings)
	for index := range bindings {
		bindings[index].WorkspaceID = codeScope.WorkspaceID
		bindings[index].RepoPrefix = codeScope.RepoPrefix
		bindings[index].ProjectID = codeScope.ProjectID
		bindings[index].ScopeID = codeScope.ScopeID
	}
	require.NoError(t, reader.ReplaceImportBindingsInScopeContext(ctx, codeScope, "main.go", bindings))
	units, err := importbinding.ListImportedUnitsForFile(ctx, reader, codeScope, "main.go")
	require.NoError(t, err)
	require.Len(t, units, 1)
	require.NotEmpty(t, units[0].Identity)
	require.Equal(t, "unit", units[0].TargetUnitID)
	require.Equal(t, []string{"unit"}, units[0].CandidateUnitIDs)
	require.Equal(t, 2, units[0].BindingCount)
	require.Equal(t, bindings, units[0].Bindings)
	nodes := []*basetypes.Node{{Kind: basetypes.KindFunction, Name: "b", Language: basetypes.LanguageGo, FilePath: "b.go", ProjectID: "p", ScopeID: scopeID, UnitID: "unit", StartLine: 2}, {Kind: basetypes.KindFunction, Name: "a", Language: basetypes.LanguageGo, FilePath: "a.go", ProjectID: "p", ScopeID: scopeID, UnitID: "unit", StartLine: 1}, {Kind: basetypes.KindFunction, Name: "other", Language: basetypes.LanguageGo, FilePath: "a.go", ProjectID: "p", ScopeID: scopeID, UnitID: "other"}}
	for _, node := range nodes {
		node.WorkspaceID = codeScope.WorkspaceID
		node.RepoPrefix = codeScope.RepoPrefix
		node.InitNodeID()
	}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, nil))
	symbols, err := importbinding.FindSymbolsInUnit(ctx, reader, codeScope, "unit")
	require.NoError(t, err)
	require.Equal(t, []*basetypes.Node{nodes[1], nodes[0]}, symbols)
}

// TestGroupBindingsByFileNormalizesCandidateIdentity verifies candidate sets are order independent.
func TestGroupBindingsByFileNormalizesCandidateIdentity(t *testing.T) {
	bindings := []graph_store.ImportBinding{
		{FilePath: `src\main.go`, Language: basetypes.LanguageGo, ImportPath: "pkg", CandidateUnitIDs: []string{"b", "a"}, ResolutionState: basetypes.ResolutionAmbiguous},
		{FilePath: "src/main.go", Language: basetypes.LanguageGo, ImportPath: "pkg", CandidateUnitIDs: []string{"a", "b"}, ResolutionState: basetypes.ResolutionAmbiguous},
	}
	files := importbinding.GroupBindingsByFile(bindings)
	require.Len(t, files, 1)
	require.Equal(t, "src/main.go", files[0].FilePath)
	require.Len(t, files[0].Units, 1)
	require.Equal(t, []string{"a", "b"}, files[0].Units[0].CandidateUnitIDs)
	require.Equal(t, 2, files[0].Units[0].BindingCount)
}

// TestGroupBindingsByFileIsolatesScopes verifies identical paths never merge across project scopes.
func TestGroupBindingsByFileIsolatesScopes(t *testing.T) {
	bindings := []graph_store.ImportBinding{
		{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "a", ScopeID: "scope-a", FilePath: "main.go", Language: basetypes.LanguageGo, ImportPath: "pkg"},
		{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "b", ScopeID: "scope-b", FilePath: "main.go", Language: basetypes.LanguageGo, ImportPath: "pkg"},
	}
	files := importbinding.GroupBindingsByFile(bindings)
	require.Len(t, files, 2)
	require.NotEqual(t, files[0].Identity, files[1].Identity)
	require.Equal(t, []string{"scope-a", "scope-b"}, []string{files[0].ScopeID, files[1].ScopeID})
}

// TestListForFileInScopeDoesNotMixProjects verifies identical file paths remain isolated by the complete scope.
func TestListForFileInScopeDoesNotMixProjects(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	firstID, err := scope.BuildScopeID("w", "r", "first")
	require.NoError(t, err)
	secondID, err := scope.BuildScopeID("w", "r", "second")
	require.NoError(t, err)
	firstScope := scope.CodeScope{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "first", ScopeID: firstID}
	secondScope := scope.CodeScope{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "second", ScopeID: secondID}
	first := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindPackage, Language: basetypes.LanguageGo, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "first", ScopeID: firstID, FilePath: "main.go", RawImportPath: "first/pkg", ImportPath: "first/pkg", LocalName: "pkg", UnitHint: langimports.ImportCodeUnitHint(basetypes.LanguageGo, "first/pkg", "", basetypes.ImportBindingKindPackage)}
	second := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindPackage, Language: basetypes.LanguageGo, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "second", ScopeID: secondID, FilePath: "main.go", RawImportPath: "second/pkg", ImportPath: "second/pkg", LocalName: "pkg", UnitHint: langimports.ImportCodeUnitHint(basetypes.LanguageGo, "second/pkg", "", basetypes.ImportBindingKindPackage)}
	stored := completeTestBindings([]graph_store.ImportBinding{first, second})
	first, second = stored[0], stored[1]
	require.NoError(t, reader.ReplaceImportBindingsInScopeContext(ctx, firstScope, "main.go", []graph_store.ImportBinding{first}))
	require.NoError(t, reader.ReplaceImportBindingsInScopeContext(ctx, secondScope, "main.go", []graph_store.ImportBinding{second}))

	result, err := importbinding.ListForFileInScope(ctx, reader, secondScope, "main.go")
	require.NoError(t, err)
	require.Equal(t, []graph_store.ImportBinding{second}, result)
}

// TestListForFileCancellation verifies reader failures are propagated.
func TestListForFileCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := importbinding.ListForFile(ctx, graph_memory.New(), "main.go")
	require.ErrorIs(t, err, context.Canceled)
}
