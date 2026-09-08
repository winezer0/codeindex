package importresolve

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestSelectBindingAt verifies source order, configuration priority, and conflicts.
func TestSelectBindingAt(t *testing.T) {
	tests := []struct {
		name     string
		bindings []graph_store.ImportBinding
		line     int
		wantPath string
		wantOK   bool
	}{
		{name: "latest visible", bindings: []graph_store.ImportBinding{{ImportPath: "a", StartLine: 1}, {ImportPath: "b", StartLine: 3}}, line: 4, wantPath: "b", wantOK: true},
		{name: "future hidden", bindings: []graph_store.ImportBinding{{ImportPath: "a", StartLine: 5}}, line: 4},
		{name: "configured wins", bindings: []graph_store.ImportBinding{{ImportPath: "a", StartLine: 5}, {ImportPath: "b", ResolutionSource: basetypes.ImportBindingSourceUserConfig}}, line: 1, wantPath: "b", wantOK: true},
		{name: "equal conflict", bindings: []graph_store.ImportBinding{{ImportPath: "a", StartLine: 1}, {ImportPath: "b", StartLine: 1}}, line: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := SelectBindingAt(test.bindings, test.line, 0)
			if ok != test.wantOK || got.ImportPath != test.wantPath {
				t.Fatalf("SelectBindingAt() = (%#v, %t)", got, ok)
			}
		})
	}
}

// TestRequiresExplicitName verifies bare-name exposure by binding kind.
func TestRequiresExplicitName(t *testing.T) {
	tests := []struct {
		name    string
		binding graph_store.ImportBinding
		want    bool
	}{
		{name: "unnamed"},
		{name: "named", binding: graph_store.ImportBinding{LocalName: "api", BindingKind: basetypes.ImportBindingKindNamed}, want: true},
		{name: "include", binding: graph_store.ImportBinding{LocalName: "api", BindingKind: basetypes.ImportBindingKindInclude}},
		{name: "wildcard", binding: graph_store.ImportBinding{LocalName: "api", BindingKind: basetypes.ImportBindingKindWildcard}},
		{name: "side effect", binding: graph_store.ImportBinding{LocalName: "api", BindingKind: basetypes.ImportBindingKindSideEffect}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := RequiresExplicitName(test.binding); got != test.want {
				t.Fatalf("RequiresExplicitName() = %t, want %t", got, test.want)
			}
		})
	}
}
