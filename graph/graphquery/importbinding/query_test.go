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
)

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
	binding := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID, FilePath: "src/main.go", RawImportPath: "fmt", ImportPath: "fmt", LocalName: "fmt", ImportedName: "fmt", UnitHint: basetypes.ImportCodeUnitHint(basetypes.LanguageGo, "fmt", "fmt", basetypes.ImportBindingKindNamed)}
	second := binding
	second.ImportPath, second.LocalName, second.ImportedName = "bytes", "bytes", "bytes"
	second.RawImportPath = "bytes"
	second.UnitHint = basetypes.ImportCodeUnitHint(basetypes.LanguageGo, "bytes", "bytes", basetypes.ImportBindingKindNamed)
	require.NoError(t, reader.ReplaceImportBindingsInScopeContext(ctx, codeScope, "src/main.go", []graph_store.ImportBinding{binding, second}))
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
	base := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID, FilePath: "src/main.ts", RawImportPath: "pkg", ImportPath: "pkg", UnitHint: basetypes.ImportCodeUnitHint(basetypes.LanguageTypeScript, "pkg", "", basetypes.ImportBindingKindNamed), StartLine: 2, StartCol: 8}
	first := base
	first.LocalName, first.ImportedName, first.BindingOrdinal = "localA", "exportedA", 0
	second := base
	second.LocalName, second.ImportedName, second.BindingOrdinal = "localB", "exportedB", 1
	later := base
	later.LocalName, later.ImportedName, later.StartLine = "localC", "exportedC", 5
	require.NoError(t, reader.ReplaceImportBindingsInScopeContext(ctx, codeScope, "src/main.ts", []graph_store.ImportBinding{later, second, first}))

	result, err := importbinding.ListForFileInScope(ctx, reader, codeScope, `src\main.ts`)
	require.NoError(t, err)
	require.Equal(t, []graph_store.ImportBinding{first, second, later}, result)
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
	first := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindPackage, Language: basetypes.LanguageGo, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "first", ScopeID: firstID, FilePath: "main.go", RawImportPath: "first/pkg", ImportPath: "first/pkg", LocalName: "pkg", UnitHint: basetypes.ImportCodeUnitHint(basetypes.LanguageGo, "first/pkg", "", basetypes.ImportBindingKindPackage)}
	second := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindPackage, Language: basetypes.LanguageGo, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "second", ScopeID: secondID, FilePath: "main.go", RawImportPath: "second/pkg", ImportPath: "second/pkg", LocalName: "pkg", UnitHint: basetypes.ImportCodeUnitHint(basetypes.LanguageGo, "second/pkg", "", basetypes.ImportBindingKindPackage)}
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
