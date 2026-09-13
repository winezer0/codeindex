package graph_memory

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestInvalidateFilesPreservesUserBindingsAndBumpsRevisionOnce(t *testing.T) {
	ctx := context.Background()
	g := New()
	codeScope := testImportScope("repo", "project")
	first := canonicalMemoryTestNode(&basetypes.Node{Name: "A", Kind: basetypes.KindFunction, FilePath: "a.go", WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	second := canonicalMemoryTestNode(&basetypes.Node{Name: "B", Kind: basetypes.KindFunction, FilePath: "b.go", WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	if err := g.AddBatchContext(ctx, []*basetypes.Node{first, second}, []*basetypes.Edge{{From: first.ID, To: second.ID, Kind: basetypes.EdgeCalls, SourceFile: "a.go"}}); err != nil {
		t.Fatal(err)
	}
	bindings := []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "a.go", ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "a.go", 0, 0), ImportPath: "generated/pkg", LocalName: "generated", ImportedName: "Run", ResolutionSource: basetypes.ImportBindingSourceParserHeuristic},
		{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "a.go", ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceUserConfig, "a.go", 0, 0), ImportPath: "configured/pkg", LocalName: "configured", ImportedName: "Run", ResolutionSource: basetypes.ImportBindingSourceUserConfig},
	}
	if err := g.ReplaceImportBindingsInScopeContext(ctx, codeScope, "a.go", bindings); err != nil {
		t.Fatal(err)
	}
	before, err := g.ProjectionRevisionContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var writer graph_store.FileInvalidationWriter = g
	nodes, edges, err := writer.InvalidateFilesContext(ctx, codeScope, []string{"b.go", "a.go", "a.go"})
	if err != nil {
		t.Fatal(err)
	}
	if nodes != 2 || edges != 1 {
		t.Fatalf("removed nodes=%d edges=%d, want 2/1", nodes, edges)
	}
	after, err := g.ProjectionRevisionContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after != before+1 {
		t.Fatalf("projection revision = %d, want one batch increment from %d", after, before)
	}
	got, err := g.ListImportBindingsInScopeContext(ctx, codeScope, "a.go")
	if err != nil || len(got) != 1 || got[0].ResolutionSource != basetypes.ImportBindingSourceUserConfig {
		t.Fatalf("bindings after invalidation = %+v, err=%v", got, err)
	}
}
