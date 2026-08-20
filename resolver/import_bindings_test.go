package resolver

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestApplyImportBinding(t *testing.T) {
	g := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repository", "project")
	if err != nil {
		t.Fatal(err)
	}
	caller := &basetypes.Node{ID: "caller", FilePath: "main.go", RepoPrefix: "repo", WorkspaceID: "workspace", RepositoryID: "repository", ProjectID: "project", ScopeID: scopeID}
	g.AddNodeContext(context.Background(), caller)
	err = g.ReplaceImportBindingsInScopeContext(context.Background(), scope.CodeScope{WorkspaceID: "workspace", RepositoryID: "repository", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID}, "main.go", []graph_store.ImportBinding{{RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID, FilePath: "main.go", LocalName: "anyignore", ImportPath: "github.com/winezer0/go-gitignore"}})
	if err != nil {
		t.Fatal(err)
	}
	r := New(g)
	resolverCtx := mustBuildResolverContext(t, context.Background(), g)
	target := basetypes.ToNode{PkgName: "anyignore", Name: "Func"}
	if err := r.applyImportBinding(resolverCtx, &basetypes.Edge{From: caller.ID}, &target); err != nil {
		t.Fatal(err)
	}
	if target.PkgName != "github.com/winezer0/go-gitignore" {
		t.Fatalf("pkg_name = %q", target.PkgName)
	}
}
