package importbinding

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// TestSortedBindingsOrdersScopeBeforeSourceLocations keeps cross-scope file pages deterministic.
func TestSortedBindingsOrdersScopeBeforeSourceLocations(t *testing.T) {
	for _, field := range []string{"workspace", "repo", "project", "scope"} {
		t.Run(field, func(t *testing.T) {
			first := graph_store.ImportBinding{FilePath: "a.go", StartLine: 9, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "s"}
			second := first
			second.StartLine = 1
			switch field {
			case "workspace":
				second.WorkspaceID = "z"
			case "repo":
				second.RepoPrefix = "z"
			case "project":
				second.ProjectID = "z"
			case "scope":
				second.ScopeID = "z"
			}
			input := []graph_store.ImportBinding{second, first}
			got := SortedBindings(input)
			if !reflect.DeepEqual(got, []graph_store.ImportBinding{first, second}) || !reflect.DeepEqual(input, []graph_store.ImportBinding{second, first}) {
				t.Fatalf("order=%+v input=%+v", got, input)
			}
		})
	}
}
