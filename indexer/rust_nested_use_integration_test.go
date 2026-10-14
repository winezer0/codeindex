package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestRustNestedUseBindingsSurviveIndexing checks grouped import leaves.
func TestRustNestedUseBindingsSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	var file *basetypes.Node
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if node.Kind == basetypes.KindFile && filepath.Base(node.FilePath) == "NestedUse.rs" {
			file = node
			break
		}
	}
	if file == nil {
		t.Fatal("missing nested use file")
	}
	reader := any(graph).(graph_store.ScopedImportBindingReader)
	codeScope := scope.CodeScope{WorkspaceID: file.WorkspaceID, RepoPrefix: file.RepoPrefix, ProjectID: file.ProjectID, ScopeID: file.ScopeID}
	for name, want := range map[string]string{"User": "crate::model", "Order": "crate::model", "Repo": "crate::service"} {
		binding, found, err := reader.FindImportBindingInScopeContext(t.Context(), codeScope, file.FilePath, name)
		if err != nil {
			t.Fatal(err)
		}
		if !found || binding.ImportPath != want || binding.ImportedName != name {
			t.Errorf("%s binding=%+v found=%v, want %s", name, binding, found, want)
		}
	}
	module, found, err := reader.FindImportBindingInScopeContext(t.Context(), codeScope, file.FilePath, "service_module")
	if err != nil {
		t.Fatal(err)
	}
	if !found || module.ImportPath != "crate::service" || module.BindingKind != basetypes.ImportBindingKindNamespace {
		t.Errorf("service module binding=%+v found=%v", module, found)
	}
}
