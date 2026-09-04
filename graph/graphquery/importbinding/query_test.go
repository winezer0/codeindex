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
	binding := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID, FilePath: "src/main.go", ImportPath: "fmt", LocalName: "fmt", ImportedName: "fmt"}
	second := binding
	second.ImportPath, second.LocalName, second.ImportedName = "bytes", "bytes", "bytes"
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

// TestListForFileCancellation verifies reader failures are propagated.
func TestListForFileCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := importbinding.ListForFile(ctx, graph_memory.New(), "main.go")
	require.ErrorIs(t, err, context.Canceled)
}
