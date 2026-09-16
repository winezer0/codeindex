package indexer

import (
	"testing"

	"github.com/winezer0/codeindex/indexer/internal/importgraph"
	"github.com/winezer0/parser/basetypes"
)

func TestParserImportBindingsUsesStructuredAliases(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: "scope",
	}}
	facts := []basetypes.ImportBindingFact{{
		ImportPath: "bs4", LocalName: "BeautifulSoup", ImportedName: "BeautifulSoup",
		StartLine: 2, BindingKind: basetypes.ImportBindingKindNamed,
	}}
	bindings := importgraph.ImportBindingFacts("main.py", basetypes.LanguagePython, pc, facts)
	if len(bindings) != 1 {
		t.Fatalf("binding count = %d", len(bindings))
	}
	got := bindings[0]
	if got.LocalName != "BeautifulSoup" || got.ImportedName != "BeautifulSoup" || got.ImportPath != "bs4" {
		t.Fatalf("binding = %+v", got)
	}
}
func TestParserImportBindingsPreservesBindingMetadata(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: "scope",
	}}
	facts := []basetypes.ImportBindingFact{{
		ImportPath: "header.h", LocalName: "header.h", ImportedName: "header.h",
		BindingKind: basetypes.ImportBindingKindSideEffect,
	}}
	bindings := importgraph.ImportBindingFacts("main.c", basetypes.LanguageC, pc, facts)
	if len(bindings) != 1 || bindings[0].BindingKind != basetypes.ImportBindingKindSideEffect {
		t.Fatalf("binding = %+v", bindings)
	}
}

func TestParserImportBindingsCompletesStandardLibraryClassification(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: "scope",
	}}
	facts := []basetypes.ImportBindingFact{{
		ImportPath: "os/exec", LocalName: "exec", BindingKind: basetypes.ImportBindingKindPackage,
	}}
	bindings := importgraph.ImportBindingFacts("main.go", basetypes.LanguageGo, pc, facts)
	if len(bindings) != 1 || bindings[0].ModuleClass != basetypes.ModuleStandardLibrary || bindings[0].ResolutionState != basetypes.ResolutionExternal {
		t.Fatalf("binding = %+v", bindings)
	}
}
