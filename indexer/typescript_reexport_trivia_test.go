package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptReExportTriviaPersists checks structured re-export symbols after indexing.
func TestTypeScriptReExportTriviaPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	scopes, err := graph.ListScopesContext(t.Context(), scope.ScopeFilter{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, codeScope := range scopes {
		bindings, err := graph.ListAllImportBindingsInScopeContext(t.Context(), codeScope)
		if err != nil {
			t.Fatal(err)
		}
		for _, binding := range bindings {
			if filepath.Base(binding.FilePath) != "ReExportTrivia.ts" || binding.BindingKind != basetypes.ImportBindingKindReExport {
				continue
			}
			if binding.ExportedName == "*" && binding.ImportPath == "./common" {
				got["*"] = "*"
				continue
			}
			if binding.ImportPath != "./users" {
				t.Fatalf("re-export path=%q", binding.ImportPath)
			}
			got[binding.ExportedName] = binding.ImportedName
		}
	}
	if len(got) != 3 || got["Account"] != "User" || got["PublicProfile"] != "Profile" || got["*"] != "*" {
		t.Fatalf("indexed re-export bindings=%v", got)
	}
}
