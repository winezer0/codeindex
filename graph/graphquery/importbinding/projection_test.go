package importbinding

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestProjectRelationsUsesCompleteScopeAndSiteIdentity(t *testing.T) {
	bindings := []graph_store.ImportBinding{
		{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "a", ScopeID: "s", FilePath: "main.ts", ImportSiteID: "site", ImportPath: "pkg", LocalName: "a", BindingKind: basetypes.ImportBindingKindNamed},
		{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "a", ScopeID: "s", FilePath: "main.ts", ImportSiteID: "site", ImportPath: "pkg", LocalName: "b", BindingKind: basetypes.ImportBindingKindNamed},
		{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "b", ScopeID: "s", FilePath: "main.ts", ImportSiteID: "site", ImportPath: "pkg", LocalName: "a", BindingKind: basetypes.ImportBindingKindNamed},
	}
	got := ProjectRelations(bindings)
	if len(got) != 2 || got[0].ProjectID != "a" || got[1].ProjectID != "b" {
		t.Fatalf("relations = %#v", got)
	}
	if got[0].Kind != basetypes.RelationImports || got[0].LocalName != "" {
		t.Fatalf("ordinary relation projection is invalid: %#v", got[0])
	}
}

func TestProjectRelationsPreservesReExportBindings(t *testing.T) {
	bindings := []graph_store.ImportBinding{
		{ImportSiteID: "site", ImportPath: "pkg", ImportedName: "a", ExportedName: "x", BindingKind: basetypes.ImportBindingKindReExport},
		{ImportSiteID: "site", ImportPath: "pkg", ImportedName: "b", ExportedName: "y", BindingKind: basetypes.ImportBindingKindReExport},
	}
	got := ProjectRelations(bindings)
	if len(got) != 2 || got[0].Kind != basetypes.RelationReExports || got[1].ExportedName != "y" {
		t.Fatalf("relations = %#v", got)
	}
}

func TestProjectRelationsDeduplicatesExactReExportBindings(t *testing.T) {
	binding := graph_store.ImportBinding{FilePath: "index.ts", ImportSiteID: "site", ImportPath: "pkg", ImportedName: "A", ExportedName: "B", BindingKind: basetypes.ImportBindingKindReExport}
	got := ProjectRelations([]graph_store.ImportBinding{binding, binding})
	if len(got) != 1 {
		t.Fatalf("relations = %#v, want one exact re-export relation", got)
	}
}

func TestProjectRelationsDoesNotMutateAuthoritativeBindings(t *testing.T) {
	bindings := []graph_store.ImportBinding{{
		WorkspaceID: "w", ScopeID: "s", FilePath: "main.go", ImportSiteID: "site",
		ImportPath: "fmt", LocalName: "fmt", BindingKind: basetypes.ImportBindingKindPackage,
		CandidateUnitIDs: []string{"candidate"},
	}}
	want := append([]graph_store.ImportBinding(nil), bindings...)
	want[0].CandidateUnitIDs = append([]string(nil), bindings[0].CandidateUnitIDs...)
	_ = ProjectRelations(bindings)
	if !reflect.DeepEqual(bindings, want) {
		t.Fatalf("authoritative bindings mutated: got %#v, want %#v", bindings, want)
	}
}
