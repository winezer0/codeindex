package indexer

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

func TestDrainShadowPersistsImportBindings(t *testing.T) {
	disk, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	defer disk.Close()

	shadow := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repository", "project")
	require.NoError(t, err)
	codeScope := scope.CodeScope{
		WorkspaceID:  "workspace",
		RepositoryID: "repository",
		RepoPrefix:   "repo",
		ProjectID:    "project",
		ScopeID:      scopeID,
	}
	binding := graph_store.ImportBinding{
		WorkspaceID:      codeScope.WorkspaceID,
		RepositoryID:     codeScope.RepositoryID,
		ScopeID:          codeScope.ScopeID,
		RepoPrefix:       "repo",
		ProjectID:        "project",
		FilePath:         "main.go",
		Language:         basetypes.LanguageGo,
		ImportPath:       "example.com/lib",
		LocalName:        "lib",
		ImportedName:     "lib",
		StartLine:        3,
		StartCol:         2,
		BindingKind:      basetypes.ImportBindingKindGoDefault,
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}
	require.NoError(t, shadow.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", []graph_store.ImportBinding{binding}))
	shadow.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", RepoPrefix: "repo",
		WorkspaceID: codeScope.WorkspaceID, RepositoryID: codeScope.RepositoryID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
	})
	require.NoError(t, disk.RegisterScopeContext(context.Background(), codeScope))

	idx := &Indexer{
		prectx: &precontext.Context{Repo: precontext.RepoContext{RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, RepositoryID: codeScope.RepositoryID}},
		logger: zap.NewNop(),
	}
	result := shadowSwapResult{active: true, shadow: shadow, disk: disk, shadowLoader: disk, scopedLoader: disk}
	require.NoError(t, idx.drainShadow(context.Background(), &result))

	got, err := disk.ListImportBindingsInScopeContext(context.Background(), codeScope, "main.go")
	require.NoError(t, err)
	require.Equal(t, []graph_store.ImportBinding{binding}, got)
}
