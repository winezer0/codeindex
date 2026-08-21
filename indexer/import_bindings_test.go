package indexer

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestParserImportBindingsUsesStructuredAliases(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{RepoPrefix: "repo", ProjectID: "project"}}
	to := basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "bs4", Name: "bs4"}
	mainEdge := basetypes.MakeEdge("file", to, basetypes.EdgeImports, "main.py", 2)
	memberTo := basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "bs4", Name: "BeautifulSoup"}
	memberEdge := basetypes.MakeEdge("file", memberTo, basetypes.EdgeImports, "main.py", 2)
	memberEdge.Alias = "BeautifulSoup"
	memberEdge.Meta = map[string]any{basetypes.MetaImportPath: "bs4", basetypes.MetaImportedName: "BeautifulSoup"}
	bindings := parserImportBindings("main.py", basetypes.LanguagePython, pc, []*basetypes.Edge{mainEdge, memberEdge})
	if len(bindings) != 1 {
		t.Fatalf("binding count = %d", len(bindings))
	}
	got := bindings[0]
	if got.LocalName != "BeautifulSoup" || got.ImportedName != "BeautifulSoup" || got.ImportPath != "bs4" {
		t.Fatalf("binding = %+v", got)
	}
}

func TestParserImportBindingsSkipsModuleBindingForNamedImports(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{RepoPrefix: "repo", ProjectID: "project"}}
	moduleTo := basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "sdk", Name: "sdk"}
	moduleEdge := basetypes.MakeEdge("file", moduleTo, basetypes.EdgeImports, "main.ts", 2)
	memberTo := basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "sdk", Name: "execute"}
	memberEdge := basetypes.MakeEdge("file", memberTo, basetypes.EdgeImports, "main.ts", 2)
	bindings := parserImportBindings("main.ts", basetypes.LanguageTypeScript, pc, []*basetypes.Edge{moduleEdge, memberEdge})
	if len(bindings) != 1 || bindings[0].LocalName != "execute" || bindings[0].ImportedName != "execute" {
		t.Fatalf("bindings = %+v", bindings)
	}
}

func TestParserImportBindingsKeepsDefaultImportAlias(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{RepoPrefix: "repo", ProjectID: "project"}}
	to := basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "sdk", Name: "sdk"}
	edge := basetypes.MakeEdge("file", to, basetypes.EdgeImports, "main.ts", 2)
	edge.Alias = "client"
	bindings := parserImportBindings("main.ts", basetypes.LanguageTypeScript, pc, []*basetypes.Edge{edge})
	if len(bindings) != 1 || bindings[0].LocalName != "client" || bindings[0].ImportedName != "sdk" {
		t.Fatalf("bindings = %+v", bindings)
	}
}

func TestParserImportBindingsUsesToNodeFallback(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{RepoPrefix: "repo"}}
	to := basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "github.com/acme/pkg", Name: "pkg"}
	edge := basetypes.MakeEdge("file", to, basetypes.EdgeImports, "main.go", 3)
	bindings := parserImportBindings("main.go", basetypes.LanguageGo, pc, []*basetypes.Edge{edge})
	if len(bindings) != 1 {
		t.Fatalf("binding count = %d", len(bindings))
	}
	if bindings[0].LocalName != "pkg" || bindings[0].ImportPath != "github.com/acme/pkg" {
		t.Fatalf("binding = %+v", bindings[0])
	}
}

func TestParserImportBindingsSkipsNonBindingEdges(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{RepoPrefix: "repo", ProjectID: "project"}}
	variants := []string{
		basetypes.ImportBindingKindSideEffect,
		basetypes.ImportBindingKindDynamic,
		basetypes.ImportBindingKindWildcard,
		basetypes.ImportBindingKindReExport,
	}
	for _, bindingKind := range variants {
		t.Run(bindingKind, func(t *testing.T) {
			edge := basetypes.MakeEdge("file", basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "sdk", Name: "sdk"}, basetypes.EdgeImports, "main.ts", 2)
			edge.Meta = map[string]any{basetypes.MetaBindingKind: bindingKind}
			if got := parserImportBindings("main.ts", basetypes.LanguageTypeScript, pc, []*basetypes.Edge{edge}); len(got) != 0 {
				t.Fatalf("bindings = %+v, want no local binding", got)
			}
		})
	}
}
