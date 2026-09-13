package graph_sqlite_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func completeTestImportBindings(bindings []graph_store.ImportBinding) []graph_store.ImportBinding {
	for i := range bindings {
		if bindings[i].ResolutionSource == "" {
			bindings[i].ResolutionSource = basetypes.ImportBindingSourceParserHeuristic
		}
		if bindings[i].ImportSiteID == "" {
			bindings[i].ImportSiteID = basetypes.BuildImportSiteID(bindings[i].ResolutionSource, bindings[i].FilePath, bindings[i].StartLine, bindings[i].StartCol)
		}
	}
	return bindings
}

func TestImportBindingsReplaceUpsertAndPriority(t *testing.T) {
	s := openConstValStore(t)
	codeScope := testImportScope("repo", "project")
	parser := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "main.go", 3, 7), RawImportPath: `"github.com/acme/lib"`, ImportPath: "github.com/acme/lib", LocalName: "lib", ImportedName: "lib", ExportedName: "PublicLib", UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindPackage, ModuleID: "github.com/acme", LogicalPath: "github.com/acme/lib", DisplayName: "lib"}, TargetUnitID: "scope\x00project\x00go\x00package\x00lib", CandidateUnitIDs: []string{"scope\x00project\x00go\x00package\x00lib"}, StartLine: 3, StartCol: 7, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, ResolutionState: basetypes.ResolutionResolved}
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", []graph_store.ImportBinding{parser}))
	semantic := parser
	semantic.WorkspaceID = codeScope.WorkspaceID
	semantic.ScopeID = codeScope.ScopeID
	semantic.ProjectID = codeScope.ProjectID
	semantic.LocalName = "actual"
	semantic.ResolutionSource = basetypes.ImportBindingSourceGoPackages
	require.NoError(t, s.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{semantic}))
	got, found, err := s.FindImportBindingInScopeContext(context.Background(), codeScope, "main.go", "actual")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, basetypes.ImportBindingSourceGoPackages, got.ResolutionSource)
	assert.Equal(t, parser.RawImportPath, got.RawImportPath)
	assert.Equal(t, parser.ImportSiteID, got.ImportSiteID)
	assert.Equal(t, parser.ExportedName, got.ExportedName)
	assert.Equal(t, parser.UnitHint, got.UnitHint)
	assert.Equal(t, parser.TargetUnitID, got.TargetUnitID)
	assert.Equal(t, parser.CandidateUnitIDs, got.CandidateUnitIDs)
	configured := semantic
	configured.LocalName = "configured"
	configured.ResolutionSource = basetypes.ImportBindingSourceUserConfig
	require.NoError(t, s.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{configured}))
	overwrite := configured
	overwrite.LocalName = "overwritten"
	overwrite.ResolutionSource = basetypes.ImportBindingSourceGoPackages
	require.NoError(t, s.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{overwrite}))
	got, found, err = s.FindImportBindingInScopeContext(context.Background(), codeScope, "main.go", "configured")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, basetypes.ImportBindingSourceUserConfig, got.ResolutionSource)
}
func TestImportBindingsRejectMissingIdentity(t *testing.T) {
	s := openConstValStore(t)
	codeScope := testImportScope("repo", "project")
	base := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportPath: "example/pkg", LocalName: "pkg", ImportedName: "pkg"}
	cases := map[string]func(*graph_store.ImportBinding){
		"scope":       func(binding *graph_store.ImportBinding) { binding.ScopeID = "" },
		"project":     func(binding *graph_store.ImportBinding) { binding.ProjectID = "" },
		"file":        func(binding *graph_store.ImportBinding) { binding.FilePath = "" },
		"import path": func(binding *graph_store.ImportBinding) { binding.ImportPath = "" },
		"local name":  func(binding *graph_store.ImportBinding) { binding.LocalName = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			binding := base
			binding.ScopeID = codeScope.ScopeID
			binding.ProjectID = codeScope.ProjectID
			mutate(&binding)
			var err error
			if name == "scope" || name == "project" {
				err = s.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{binding})
			} else {
				err = s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", []graph_store.ImportBinding{binding})
			}
			require.Error(t, err)
		})
	}
}
func TestImportBindingsCompleteScopeIsolation(t *testing.T) {
	s := openConstValStore(t)
	firstID, err := scope.BuildScopeID("ws-a", "same", ".")
	require.NoError(t, err)
	secondID, err := scope.BuildScopeID("ws-b", "same", ".")
	require.NoError(t, err)
	first := scope.CodeScope{WorkspaceID: "ws-a", RepoPrefix: "same", ProjectID: ".", ScopeID: firstID}
	second := scope.CodeScope{WorkspaceID: "ws-b", RepoPrefix: "same", ProjectID: ".", ScopeID: secondID}
	row := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, RepoPrefix: "same", ProjectID: ".", FilePath: "main.go", ImportPath: "test/first", LocalName: "first", ImportedName: "first"}
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), first, "main.go", completeTestImportBindings([]graph_store.ImportBinding{row})))
	row.LocalName = "second"
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), second, "main.go", completeTestImportBindings([]graph_store.ImportBinding{row})))
	got, err := s.ListImportBindingsInScopeContext(context.Background(), first, "main.go")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "first", got[0].LocalName)
	got, err = s.ListImportBindingsInScopeContext(context.Background(), second, "main.go")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "second", got[0].LocalName)
}
func TestImportBindingsDeleteIsRepoScoped(t *testing.T) {
	s := openConstValStore(t)
	first := testImportScope("repo-a", ".")
	second := testImportScope("repo-b", ".")
	rows := []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "src/main.go", ImportPath: "test/a", LocalName: "a", ImportedName: "a", StartLine: 1, StartCol: 1}, {BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "src/main.go", ImportPath: "test/b", LocalName: "b", ImportedName: "b", StartLine: 1, StartCol: 1}}
	rows = completeTestImportBindings(rows)
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), first, "src/main.go", rows[:1]))
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), second, "src/main.go", rows[1:]))
	s.EvictFileContext(context.Background(), "src/main.go")
	_, found, err := s.FindImportBindingInScopeContext(context.Background(), first, "src/main.go", "a")
	require.NoError(t, err)
	assert.True(t, found)
	require.NoError(t, s.DeleteImportBindingsInScopeContext(context.Background(), first, "src/main.go"))
	_, found, err = s.FindImportBindingInScopeContext(context.Background(), first, "src/main.go", "a")
	require.NoError(t, err)
	assert.False(t, found)
	_, found, err = s.FindImportBindingInScopeContext(context.Background(), second, "src/main.go", "b")
	require.NoError(t, err)
	assert.True(t, found)
}
func TestImportBindingsSamePositionUsesBindingOrdinal(t *testing.T) {
	s := openConstValStore(t)
	codeScope := testImportScope("repo", ".")
	rows := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, FilePath: "main.ts", ImportPath: "pkg", LocalName: "a", ImportedName: "a", StartLine: 1, StartCol: 0, BindingOrdinal: 0},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, FilePath: "main.ts", ImportPath: "pkg", LocalName: "b", ImportedName: "b", StartLine: 1, StartCol: 0, BindingOrdinal: 1},
	}
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.ts", completeTestImportBindings(rows)))
	got, err := s.ListImportBindingsInScopeContext(context.Background(), codeScope, "main.ts")
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, 0, got[0].BindingOrdinal)
	assert.Equal(t, 1, got[1].BindingOrdinal)
}

func TestImportBindingsPageFiltersAndPaginatesInStorage(t *testing.T) {
	s := openConstValStore(t)
	codeScope := testImportScope("repo", ".")
	rows := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "a.go", ImportPath: "example/service", LocalName: "a", ImportedName: "a", TargetUnitID: "unit-a", ResolutionState: basetypes.ResolutionResolved, StartLine: 1},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "a.go", ImportPath: "example/service", LocalName: "a2", ImportedName: "a2", TargetUnitID: "unit-a", ResolutionState: basetypes.ResolutionResolved, StartLine: 2},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "b.go", ImportPath: "example/service/sub", LocalName: "b", ImportedName: "b", TargetUnitID: "unit-b", ResolutionState: basetypes.ResolutionResolved, StartLine: 2},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguagePython, FilePath: "c.py", ImportPath: "example/service", LocalName: "c", ImportedName: "c", CandidateUnitIDs: []string{"unit-c", "unit-d"}, ResolutionState: basetypes.ResolutionAmbiguous, StartLine: 3},
	}
	rows = completeTestImportBindings(rows)
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "a.go", rows[:2]))
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "b.go", rows[2:3]))
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "c.py", rows[3:]))
	page, err := s.ListImportBindingsPageInScopeContext(context.Background(), codeScope, graph_store.ImportBindingPageQuery{Language: basetypes.LanguageGo, ImportPath: "service", Limit: 1, Offset: 1})
	require.NoError(t, err)
	require.Equal(t, 2, page.TotalFiles)
	require.Equal(t, 3, page.TotalBindings)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "b.go", page.Items[0].FilePath)
	page, err = s.ListImportBindingsPageInScopeContext(context.Background(), codeScope, graph_store.ImportBindingPageQuery{UnitID: "unit-c", Limit: 10})
	require.NoError(t, err)
	require.Equal(t, 1, page.TotalFiles)
	require.Equal(t, 1, page.TotalBindings)
	require.Equal(t, "c.py", page.Items[0].FilePath)
	updated := page.Items[0]
	updated.CandidateUnitIDs = []string{"unit-e", "unit-f"}
	require.NoError(t, s.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{updated}))
	page, err = s.ListImportBindingsPageInScopeContext(context.Background(), codeScope, graph_store.ImportBindingPageQuery{UnitID: "unit-c", Limit: 10})
	require.NoError(t, err)
	require.Zero(t, page.TotalBindings)
	page, err = s.ListImportBindingsPageInScopeContext(context.Background(), codeScope, graph_store.ImportBindingPageQuery{UnitID: "unit-f", Limit: 10})
	require.NoError(t, err)
	require.Equal(t, 1, page.TotalBindings)
	page, err = s.ListImportBindingsPageInScopeContext(context.Background(), codeScope, graph_store.ImportBindingPageQuery{Language: basetypes.LanguageGo, Limit: 1})
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	require.Equal(t, []string{"a", "a2"}, []string{page.Items[0].LocalName, page.Items[1].LocalName})
	require.NoError(t, s.DeleteImportBindingsInScopeContext(context.Background(), codeScope, "c.py"))
	page, err = s.ListImportBindingsPageInScopeContext(context.Background(), codeScope, graph_store.ImportBindingPageQuery{UnitID: "unit-f", Limit: 10})
	require.NoError(t, err)
	require.Zero(t, page.TotalBindings)
}
func TestEvictRepoKeepsUserConfigImportBindings(t *testing.T) {
	s := openConstValStore(t)
	codeScope := testImportScope("repo", "project")
	derived := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed,
		FilePath: "main.go", Language: basetypes.LanguageGo, ImportPath: "test/derived", LocalName: "derived", ImportedName: "derived", StartLine: 1, StartCol: 1,
	}
	configured := derived
	configured.WorkspaceID = codeScope.WorkspaceID
	configured.ScopeID = codeScope.ScopeID
	configured.ProjectID = codeScope.ProjectID
	configured.LocalName = "configured"
	configured.StartCol = 2
	configured.ResolutionSource = basetypes.ImportBindingSourceUserConfig
	configured.ImportSiteID = basetypes.BuildImportSiteID(configured.ResolutionSource, configured.FilePath, configured.StartLine, configured.StartCol)
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", completeTestImportBindings([]graph_store.ImportBinding{derived})))
	require.NoError(t, s.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{configured}))
	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", RepoPrefix: "repo"})
	s.EvictRepoContext(context.Background(), scope.RepositoryScope{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix})
	_, found, err := s.FindImportBindingInScopeContext(context.Background(), codeScope, "main.go", "derived")
	require.NoError(t, err)
	require.False(t, found)
	got, found, err := s.FindImportBindingInScopeContext(context.Background(), codeScope, "main.go", "configured")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, basetypes.ImportBindingSourceUserConfig, got.ResolutionSource)
}
func testImportScope(repoPrefix, projectID string) scope.CodeScope {
	workspaceID := "test-workspace-" + repoPrefix
	scopeID, err := scope.BuildScopeID(workspaceID, repoPrefix, projectID)
	if err != nil {
		panic(err)
	}
	return scope.CodeScope{WorkspaceID: workspaceID, RepoPrefix: repoPrefix, ProjectID: projectID, ScopeID: scopeID}
}
