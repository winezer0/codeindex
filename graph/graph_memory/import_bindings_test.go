package graph_memory

import (
	"context"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestImportBindingsReplaceAndUpsert(t *testing.T) {
	g := New()
	parserBinding := graph_store.ImportBinding{RepoPrefix: "repo", ProjectID: "project", FilePath: "main.go", ImportPath: "github.com/winezer0/go-gitignore", LocalName: "go-gitignore", StartLine: 3, StartCol: 7, ResolutionSource: "parser_heuristic"}
	if err := g.ReplaceImportBindingsContext(context.Background(), "repo", "main.go", []graph_store.ImportBinding{parserBinding}); err != nil {
		t.Fatal(err)
	}
	semanticBinding := parserBinding
	semanticBinding.LocalName = "anyignore"
	semanticBinding.ResolutionSource = "go_packages"
	if err := g.UpsertImportBindingsContext(context.Background(), []graph_store.ImportBinding{semanticBinding}); err != nil {
		t.Fatal(err)
	}
	got, found, err := g.FindImportBindingContext(context.Background(), "repo", "project", "main.go", "anyignore")
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if got.LocalName != "anyignore" || got.ResolutionSource != "go_packages" {
		t.Fatalf("binding=%+v", got)
	}
}

func TestImportBindingsKeepUserConfiguration(t *testing.T) {
	g := New()
	configured := graph_store.ImportBinding{RepoPrefix: "repo", ProjectID: "project", FilePath: "main.go", LocalName: "configured", StartLine: 3, StartCol: 7, ResolutionSource: "user_config"}
	if err := g.ReplaceImportBindingsContext(context.Background(), "repo", "main.go", []graph_store.ImportBinding{configured}); err != nil {
		t.Fatal(err)
	}
	semantic := configured
	semantic.LocalName = "semantic"
	semantic.ResolutionSource = "go_packages"
	if err := g.UpsertImportBindingsContext(context.Background(), []graph_store.ImportBinding{semantic}); err != nil {
		t.Fatal(err)
	}
	got, found, err := g.FindImportBindingContext(context.Background(), "repo", "project", "main.go", "configured")
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if got.ResolutionSource != "user_config" {
		t.Fatalf("source=%q", got.ResolutionSource)
	}
}

func TestImportBindingsListUsesResolutionPriority(t *testing.T) {
	g := New()
	rows := []graph_store.ImportBinding{
		{RepoPrefix: "repo", ProjectID: "project", FilePath: "main.go", LocalName: "pkg", StartLine: 3, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic},
		{RepoPrefix: "repo", ProjectID: "project", FilePath: "main.go", LocalName: "pkg", StartLine: 2, ResolutionSource: basetypes.ImportBindingSourceUserConfig},
	}
	if err := g.ReplaceImportBindingsContext(context.Background(), "repo", "main.go", rows); err != nil {
		t.Fatal(err)
	}
	got, err := g.ListImportBindingsContext(context.Background(), "repo", "project", "main.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ResolutionSource != basetypes.ImportBindingSourceUserConfig {
		t.Fatalf("bindings=%+v", got)
	}
}

func TestDeleteImportBindingsIsRepoScoped(t *testing.T) {
	g := New()
	bindings := []graph_store.ImportBinding{
		{RepoPrefix: "repo-a", ProjectID: "project", FilePath: "src/main.go", LocalName: "a", StartLine: 1, StartCol: 1},
		{RepoPrefix: "repo-b", ProjectID: "project", FilePath: "src/main.go", LocalName: "b", StartLine: 1, StartCol: 1},
	}
	for _, binding := range bindings {
		if err := g.ReplaceImportBindingsContext(context.Background(), binding.RepoPrefix, binding.FilePath, []graph_store.ImportBinding{binding}); err != nil {
			t.Fatal(err)
		}
	}
	g.EvictFileContext(context.Background(), "src/main.go")
	if _, found, err := g.FindImportBindingContext(context.Background(), "repo-a", "project", "src/main.go", "a"); err != nil || !found {
		t.Fatalf("repo-a binding found=%v err=%v", found, err)
	}
	if err := g.DeleteImportBindingsContext(context.Background(), "repo-a", "src/main.go"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := g.FindImportBindingContext(context.Background(), "repo-a", "project", "src/main.go", "a"); err != nil || found {
		t.Fatalf("repo-a binding found=%v err=%v", found, err)
	}
	if _, found, err := g.FindImportBindingContext(context.Background(), "repo-b", "project", "src/main.go", "b"); err != nil || !found {
		t.Fatalf("repo-b binding found=%v err=%v", found, err)
	}
}

func TestDrainImportBindingsIsDeterministicAndClearsStorage(t *testing.T) {
	g := New()
	rows := []graph_store.ImportBinding{
		{RepoPrefix: "repo", ProjectID: "project", FilePath: "z.go", LocalName: "z", StartLine: 1},
		{RepoPrefix: "repo", ProjectID: "project", FilePath: "a.go", LocalName: "a", StartLine: 1},
	}
	for _, row := range rows {
		if err := g.ReplaceImportBindingsContext(context.Background(), row.RepoPrefix, row.FilePath, []graph_store.ImportBinding{row}); err != nil {
			t.Fatal(err)
		}
	}

	got := g.DrainImportBindings()
	want := []graph_store.ImportBinding{rows[1], rows[0]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("drained bindings = %+v, want %+v", got, want)
	}
	remaining, err := g.ListImportBindingsContext(context.Background(), "repo", "project", "a.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("remaining bindings = %+v, want empty", remaining)
	}
}
