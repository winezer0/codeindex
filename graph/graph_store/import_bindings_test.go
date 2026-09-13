package graph_store

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestValidateImportBindingRequiresPersistedIdentity(t *testing.T) {
	binding := ImportBinding{
		ScopeID: "scope", ProjectID: "project", FilePath: "main.go", Language: basetypes.LanguageGo,
		ImportPath: "pkg", LocalName: "pkg", BindingKind: basetypes.ImportBindingKindPackage,
	}
	if err := ValidateImportBinding(binding); err == nil {
		t.Fatal("expected missing resolution source error")
	}
	binding.ResolutionSource = basetypes.ImportBindingSourceParserHeuristic
	if err := ValidateImportBinding(binding); err == nil {
		t.Fatal("expected missing import site ID error")
	}
	binding.ImportSiteID = basetypes.BuildImportSiteID(binding.ResolutionSource, binding.FilePath, 1, 0)
	if err := ValidateImportBinding(binding); err != nil {
		t.Fatal(err)
	}
}
