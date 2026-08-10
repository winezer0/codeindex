package graph_sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestImportBindingsReplaceUpsertAndPriority(t *testing.T) {
	s := openConstValStore(t)
	parser := graph_store.ImportBinding{RepoPrefix: "repo", ProjectID: "project", FilePath: "main.go", ImportPath: "github.com/acme/lib", LocalName: "lib", StartLine: 3, StartCol: 7, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic}
	require.NoError(t, s.ReplaceImportBindings("repo", "main.go", []graph_store.ImportBinding{parser}))
	semantic := parser
	semantic.LocalName = "actual"
	semantic.ResolutionSource = basetypes.ImportBindingSourceGoPackages
	require.NoError(t, s.UpsertImportBindings([]graph_store.ImportBinding{semantic}))
	got, found, err := s.FindImportBinding("repo", "project", "main.go", "actual")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, basetypes.ImportBindingSourceGoPackages, got.ResolutionSource)

	configured := semantic
	configured.LocalName = "configured"
	configured.ResolutionSource = basetypes.ImportBindingSourceUserConfig
	require.NoError(t, s.UpsertImportBindings([]graph_store.ImportBinding{configured}))
	overwrite := configured
	overwrite.LocalName = "overwritten"
	overwrite.ResolutionSource = basetypes.ImportBindingSourceGoPackages
	require.NoError(t, s.UpsertImportBindings([]graph_store.ImportBinding{overwrite}))
	got, found, err = s.FindImportBinding("repo", "project", "main.go", "configured")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, basetypes.ImportBindingSourceUserConfig, got.ResolutionSource)
}

func TestImportBindingsDeleteIsRepoScoped(t *testing.T) {
	s := openConstValStore(t)
	rows := []graph_store.ImportBinding{{RepoPrefix: "repo-a", FilePath: "src/main.go", LocalName: "a", StartLine: 1, StartCol: 1}, {RepoPrefix: "repo-b", FilePath: "src/main.go", LocalName: "b", StartLine: 1, StartCol: 1}}
	require.NoError(t, s.ReplaceImportBindings("repo-a", "src/main.go", rows[:1]))
	require.NoError(t, s.ReplaceImportBindings("repo-b", "src/main.go", rows[1:]))
	s.EvictFile("src/main.go")
	_, found, err := s.FindImportBinding("repo-a", "", "src/main.go", "a")
	require.NoError(t, err)
	assert.True(t, found)
	require.NoError(t, s.DeleteImportBindings("repo-a", "src/main.go"))
	_, found, err = s.FindImportBinding("repo-a", "", "src/main.go", "a")
	require.NoError(t, err)
	assert.False(t, found)
	_, found, err = s.FindImportBinding("repo-b", "", "src/main.go", "b")
	require.NoError(t, err)
	assert.True(t, found)
}

func TestEvictRepoKeepsUserConfigImportBindings(t *testing.T) {
	s := openConstValStore(t)
	derived := graph_store.ImportBinding{
		RepoPrefix: "repo", ProjectID: "project", FilePath: "main.go", LocalName: "derived", StartLine: 1, StartCol: 1,
	}
	configured := derived
	configured.LocalName = "configured"
	configured.StartCol = 2
	configured.ResolutionSource = basetypes.ImportBindingSourceUserConfig
	require.NoError(t, s.ReplaceImportBindings("repo", "main.go", []graph_store.ImportBinding{derived}))
	require.NoError(t, s.UpsertImportBindings([]graph_store.ImportBinding{configured}))
	s.AddNode(&basetypes.Node{ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", RepoPrefix: "repo"})

	s.EvictRepo("repo")
	_, found, err := s.FindImportBinding("repo", "project", "main.go", "derived")
	require.NoError(t, err)
	require.False(t, found)
	got, found, err := s.FindImportBinding("repo", "project", "main.go", "configured")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, basetypes.ImportBindingSourceUserConfig, got.ResolutionSource)
}
