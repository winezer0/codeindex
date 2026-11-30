package indexer

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	shadowpublication "github.com/winezer0/codeindex/indexer/internal/shadow"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestDrainShadowPersistsImportBindings(t *testing.T) {
	disk, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, disk.Close()) })
	shadow := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	require.NoError(t, err)
	codeScope := scope.CodeScope{
		WorkspaceID: "workspace",
		RepoPrefix:  "repo",
		ProjectID:   "project",
		ScopeID:     scopeID,
	}
	binding := graph_store.ImportBinding{
		WorkspaceID:      codeScope.WorkspaceID,
		ScopeID:          codeScope.ScopeID,
		RepoPrefix:       "repo",
		ProjectID:        "project",
		FilePath:         "main.go",
		Language:         basetypes.LanguageGo,
		ImportSiteID:     basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "main.go", 3, 2),
		ImportPath:       "example.com/lib",
		LocalName:        "lib",
		ImportedName:     "lib",
		CandidateUnitIDs: []string{},
		StartLine:        3,
		StartCol:         2,
		BindingKind:      basetypes.ImportBindingKindPackage,
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}
	require.NoError(t, shadow.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", []graph_store.ImportBinding{binding}))
	node := &basetypes.Node{
		Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", RepoPrefix: "repo",
		WorkspaceID: codeScope.WorkspaceID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
	}
	node.InitNodeID()
	require.NoError(t, shadow.AddNodeContext(context.Background(), node))
	require.NoError(t, disk.RegisterScopeContext(context.Background(), codeScope))
	idx := &Indexer{
		repoPrefix:  codeScope.RepoPrefix,
		workspaceID: codeScope.WorkspaceID,
		prectx:      &precontext.Context{Repo: precontext.RepoContext{RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID}},
	}
	result := shadowpublication.SwapResult{Active: true, Shadow: shadow, Disk: disk}
	require.NoError(t, idx.drainShadow(context.Background(), &result, nil))
	require.True(t, result.MetadataCommitted)
	require.Same(t, disk, idx.graph)
	persisted, err := disk.GetNodeContext(context.Background(), node.ID)
	require.NoError(t, err)
	require.Equal(t, node, persisted)
	got, err := disk.ListImportBindingsInScopeContext(context.Background(), codeScope, "main.go")
	require.NoError(t, err)
	require.Equal(t, []graph_store.ImportBinding{binding}, got)
}
