package queryprojection

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestImportProjectionPreservesAllFields verifies detached facts and canonical group identities.
func TestImportProjectionPreservesAllFields(t *testing.T) {
	stored := graph_store.ImportBinding{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "s", FilePath: "a.go", Language: basetypes.LanguageGo,
		ImportSiteID: "site", RawImportPath: "raw", ImportPath: "path", LocalName: "local", ImportedName: "member", ExportedName: "exported", DeclaredPackageName: "pkg",
		UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindPackage, ModuleID: "module", LogicalPath: "logical", DisplayName: "display"}, TargetUnitID: "unit", CandidateUnitIDs: []string{"unit"}, StartLine: 3, StartCol: 4, BindingOrdinal: 2, BindingKind: basetypes.ImportBindingKindNamed, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, Origin: basetypes.OriginASTResolved, ModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionResolved}
	want := toolscontract.ImportBinding{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "s", FilePath: "a.go", Language: basetypes.LanguageGo,
		ImportSiteID: "site", RawImportPath: "raw", ImportPath: "path", LocalName: "local", ImportedName: "member", ExportedName: "exported", DeclaredPackageName: "pkg",
		UnitHint: toolscontract.ImportCodeUnitHint{UnitKind: basetypes.CodeUnitKindPackage, ModuleID: "module", LogicalPath: "logical", DisplayName: "display"}, TargetUnitID: "unit", CandidateUnitIDs: []string{"unit"}, StartLine: 3, StartCol: 4, BindingOrdinal: 2, BindingKind: basetypes.ImportBindingKindNamed, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, Origin: basetypes.OriginASTResolved, ModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionResolved}
	got := ImportBindingFromStored(stored)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("binding=%+v want=%+v", got, want)
	}
	native := importbinding.GroupBindingsByFile([]graph_store.ImportBinding{stored})
	files := ImportFiles(native)
	wantFiles := []toolscontract.ImportBindingFileGroup{{Identity: native[0].Identity, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "s", FilePath: "a.go", BindingCount: 1, Units: []toolscontract.ImportBindingUnitGroup{{Identity: native[0].Units[0].Identity, HintUnitKind: basetypes.CodeUnitKindPackage, HintModuleID: "module", HintLogicalPath: "logical", HintDisplayName: "display", TargetUnitID: "unit", CandidateUnitIDs: []string{"unit"}, ResolutionState: basetypes.ResolutionResolved, BindingCount: 1, Bindings: []toolscontract.ImportBinding{want}}}}}
	if !reflect.DeepEqual(files, wantFiles) {
		t.Fatalf("groups=%+v want=%+v", files, wantFiles)
	}
	got.CandidateUnitIDs[0], files[0].Units[0].CandidateUnitIDs[0], files[0].Units[0].Bindings[0].CandidateUnitIDs[0] = "changed", "changed", "changed"
	if stored.CandidateUnitIDs[0] != "unit" || native[0].Units[0].CandidateUnitIDs[0] != "unit" {
		t.Fatal("public projection mutated authoritative facts")
	}
	if !reflect.DeepEqual(ImportFiles(nil), []toolscontract.ImportBindingFileGroup{}) || !reflect.DeepEqual(ImportBindingFromStored(graph_store.ImportBinding{}).CandidateUnitIDs, []string{}) {
		t.Fatal("empty collections lost their array representation")
	}
}
