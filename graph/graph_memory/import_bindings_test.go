package graph_memory

import (
	"context"
	"reflect"
	"testing"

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

func TestImportBindingsReplaceAndUpsert(t *testing.T) {
	g := New()
	codeScope := testImportScope("repo", "project")
	parserBinding := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "main.go", 3, 7), ImportPath: "github.com/winezer0/go-gitignore", LocalName: "go-gitignore", ImportedName: "go-gitignore", StartLine: 3, StartCol: 7, ResolutionSource: "parser_heuristic"}
	if err := g.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", []graph_store.ImportBinding{parserBinding}); err != nil {
		t.Fatal(err)
	}
	semanticBinding := parserBinding
	semanticBinding.WorkspaceID = codeScope.WorkspaceID
	semanticBinding.ScopeID = codeScope.ScopeID
	semanticBinding.ProjectID = codeScope.ProjectID
	semanticBinding.LocalName = "anyignore"
	semanticBinding.ResolutionSource = "go_packages"
	if err := g.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{semanticBinding}); err != nil {
		t.Fatal(err)
	}
	got, found, err := g.FindImportBindingInScopeContext(context.Background(), codeScope, "main.go", "anyignore")
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if got.LocalName != "anyignore" || got.ResolutionSource != "go_packages" {
		t.Fatalf("binding=%+v", got)
	}
}
func TestImportBindingsRejectMissingIdentity(t *testing.T) {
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
			graph := New()
			var err error
			if name == "scope" || name == "project" {
				err = graph.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{binding})
			} else {
				err = graph.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", []graph_store.ImportBinding{binding})
			}
			if err == nil {
				t.Fatal("expected invalid import binding to be rejected")
			}
		})
	}
}

func TestImportBindingPageUsesCompleteFilesAndCandidateFilter(t *testing.T) {
	g := New()
	codeScope := testImportScope("repo", "project")
	first := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "a.go", ImportPath: "pkg/a", LocalName: "a1", ImportedName: "a1", StartLine: 1},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "a.go", ImportPath: "pkg/a", LocalName: "a2", ImportedName: "a2", StartLine: 2},
	}
	second := []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "b.go", ImportPath: "pkg/b", LocalName: "b", ImportedName: "b", CandidateUnitIDs: []string{"unit-b", "unit-c"}, ResolutionState: basetypes.ResolutionAmbiguous, StartLine: 1}}
	if err := g.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "a.go", completeTestImportBindings(first)); err != nil {
		t.Fatal(err)
	}
	if err := g.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "b.go", completeTestImportBindings(second)); err != nil {
		t.Fatal(err)
	}
	page, err := g.ListImportBindingsPageInScopeContext(context.Background(), codeScope, graph_store.ImportBindingPageQuery{Language: basetypes.LanguageGo, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalFiles != 2 || page.TotalBindings != 3 || len(page.Items) != 2 || page.Items[0].FilePath != "a.go" || page.Items[1].FilePath != "a.go" {
		t.Fatalf("page = %#v", page)
	}
	page, err = g.ListImportBindingsPageInScopeContext(context.Background(), codeScope, graph_store.ImportBindingPageQuery{UnitID: "unit-c", Limit: 10})
	if err != nil || page.TotalFiles != 1 || page.TotalBindings != 1 || len(page.Items) != 1 || page.Items[0].FilePath != "b.go" {
		t.Fatalf("candidate page = %#v, err = %v", page, err)
	}
}
func TestImportBindingsCompleteScopeIsolation(t *testing.T) {
	g := New()
	firstID, err := scope.BuildScopeID("ws-a", "same", ".")
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := scope.BuildScopeID("ws-b", "same", ".")
	if err != nil {
		t.Fatal(err)
	}
	first := scope.CodeScope{WorkspaceID: "ws-a", RepoPrefix: "same", ProjectID: ".", ScopeID: firstID}
	second := scope.CodeScope{WorkspaceID: "ws-b", RepoPrefix: "same", ProjectID: ".", ScopeID: secondID}
	row := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, RepoPrefix: "same", ProjectID: ".", FilePath: "main.go", ImportPath: "test/first", LocalName: "first", ImportedName: "first"}
	if err := g.ReplaceImportBindingsInScopeContext(context.Background(), first, "main.go", completeTestImportBindings([]graph_store.ImportBinding{row})); err != nil {
		t.Fatal(err)
	}
	row.LocalName = "second"
	if err := g.ReplaceImportBindingsInScopeContext(context.Background(), second, "main.go", completeTestImportBindings([]graph_store.ImportBinding{row})); err != nil {
		t.Fatal(err)
	}
	got, err := g.ListImportBindingsInScopeContext(context.Background(), first, "main.go")
	if err != nil || len(got) != 1 || got[0].LocalName != "first" {
		t.Fatalf("first scope bindings=%+v err=%v", got, err)
	}
	got, err = g.ListImportBindingsInScopeContext(context.Background(), second, "main.go")
	if err != nil || len(got) != 1 || got[0].LocalName != "second" {
		t.Fatalf("second scope bindings=%+v err=%v", got, err)
	}
}
func TestImportBindingsKeepUserConfiguration(t *testing.T) {
	g := New()
	codeScope := testImportScope("repo", "project")
	configured := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceUserConfig, "main.go", 3, 7), ImportPath: "test/configured", LocalName: "configured", ImportedName: "configured", StartLine: 3, StartCol: 7, ResolutionSource: "user_config"}
	if err := g.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", []graph_store.ImportBinding{configured}); err != nil {
		t.Fatal(err)
	}
	semantic := configured
	semantic.WorkspaceID = codeScope.WorkspaceID
	semantic.ScopeID = codeScope.ScopeID
	semantic.ProjectID = codeScope.ProjectID
	semantic.LocalName = "semantic"
	semantic.ResolutionSource = "go_packages"
	if err := g.UpsertImportBindingsInScopeContext(context.Background(), []graph_store.ImportBinding{semantic}); err != nil {
		t.Fatal(err)
	}
	got, found, err := g.FindImportBindingInScopeContext(context.Background(), codeScope, "main.go", "configured")
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if got.ResolutionSource != "user_config" {
		t.Fatalf("source=%q", got.ResolutionSource)
	}
}
func TestImportBindingsListUsesResolutionPriority(t *testing.T) {
	g := New()
	codeScope := testImportScope("repo", "project")
	rows := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "main.go", 3, 0), ImportPath: "test/pkg", LocalName: "pkg", ImportedName: "pkg", StartLine: 3, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceUserConfig, "main.go", 2, 0), ImportPath: "test/pkg", LocalName: "pkg", ImportedName: "pkg", StartLine: 2, ResolutionSource: basetypes.ImportBindingSourceUserConfig},
	}
	if err := g.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", rows); err != nil {
		t.Fatal(err)
	}
	got, err := g.ListImportBindingsInScopeContext(context.Background(), codeScope, "main.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ResolutionSource != basetypes.ImportBindingSourceUserConfig {
		t.Fatalf("bindings=%+v", got)
	}
}
func TestImportBindingsSamePositionUsesBindingOrdinal(t *testing.T) {
	g := New()
	codeScope := testImportScope("repo", "project")
	rows := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, FilePath: "main.ts", ImportPath: "pkg", LocalName: "a", ImportedName: "a", StartLine: 1, StartCol: 0, BindingOrdinal: 0},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageTypeScript, FilePath: "main.ts", ImportPath: "pkg", LocalName: "b", ImportedName: "b", StartLine: 1, StartCol: 0, BindingOrdinal: 1},
	}
	if err := g.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.ts", completeTestImportBindings(rows)); err != nil {
		t.Fatal(err)
	}
	got, err := g.ListImportBindingsInScopeContext(context.Background(), codeScope, "main.ts")
	if err != nil || len(got) != 2 || got[0].BindingOrdinal != 0 || got[1].BindingOrdinal != 1 {
		t.Fatalf("bindings=%+v err=%v", got, err)
	}
}
func TestDeleteImportBindingsIsRepoScoped(t *testing.T) {
	g := New()
	first := testImportScope("repo-a", "project")
	second := testImportScope("repo-b", "project")
	bindings := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "src/main.go", ImportPath: "test/a", LocalName: "a", ImportedName: "a", StartLine: 1, StartCol: 1, ScopeID: first.ScopeID},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "src/main.go", ImportPath: "test/b", LocalName: "b", ImportedName: "b", StartLine: 1, StartCol: 1, ScopeID: second.ScopeID},
	}
	for _, binding := range bindings {
		codeScope := first
		if binding.ScopeID == second.ScopeID {
			codeScope = second
		}
		if err := g.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, binding.FilePath, completeTestImportBindings([]graph_store.ImportBinding{binding})); err != nil {
			t.Fatal(err)
		}
	}
	g.EvictFileContext(context.Background(), "src/main.go")
	if _, found, err := g.FindImportBindingInScopeContext(context.Background(), first, "src/main.go", "a"); err != nil || !found {
		t.Fatalf("repo-a binding found=%v err=%v", found, err)
	}
	if err := g.DeleteImportBindingsInScopeContext(context.Background(), first, "src/main.go"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := g.FindImportBindingInScopeContext(context.Background(), first, "src/main.go", "a"); err != nil || found {
		t.Fatalf("repo-a binding found=%v err=%v", found, err)
	}
	if _, found, err := g.FindImportBindingInScopeContext(context.Background(), second, "src/main.go", "b"); err != nil || !found {
		t.Fatalf("repo-b binding found=%v err=%v", found, err)
	}
}
func TestSnapshotImportBindingsIsDeterministicAndRetainsStorage(t *testing.T) {
	g := New()
	codeScope := testImportScope("repo", "project")
	rows := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "z.go", ImportPath: "test/z", LocalName: "z", ImportedName: "z", StartLine: 1},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "a.go", ImportPath: "test/a", LocalName: "a", ImportedName: "a", StartLine: 1},
	}
	for i := range rows {
		completed := completeTestImportBindings(rows[i : i+1])
		if err := g.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, rows[i].FilePath, completed); err != nil {
			t.Fatal(err)
		}
	}
	got := g.SnapshotImportBindings()
	for i := range rows {
		rows[i].WorkspaceID = codeScope.WorkspaceID
		rows[i].CandidateUnitIDs = graph_store.NormalizeImportCandidates(rows[i].CandidateUnitIDs)
		rows[i].ScopeID = codeScope.ScopeID
		rows[i].RepoPrefix = codeScope.RepoPrefix
		rows[i].ProjectID = codeScope.ProjectID
	}
	want := []graph_store.ImportBinding{rows[1], rows[0]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("drained bindings = %+v, want %+v", got, want)
	}
	remaining, err := g.ListImportBindingsInScopeContext(context.Background(), codeScope, "a.go")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(remaining, []graph_store.ImportBinding{rows[1]}) {
		t.Fatalf("remaining bindings = %+v, want %+v", remaining, rows[1])
	}
}
func testImportScope(repoPrefix, projectID string) scope.CodeScope {
	workspaceID := "test-workspace-" + repoPrefix
	scopeID, err := scope.BuildScopeID(workspaceID, repoPrefix, projectID)
	if err != nil {
		panic(err)
	}
	return scope.CodeScope{WorkspaceID: workspaceID, RepoPrefix: repoPrefix, ProjectID: projectID, ScopeID: scopeID}
}
