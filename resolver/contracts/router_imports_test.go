package contracts

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestBoundRouterMountTargets checks aliases, complete scope, ambiguity and unresolved imports.
func TestBoundRouterMountTargets(t *testing.T) {
	for _, test := range []struct {
		name     string
		child    string
		mutate   func(*routerMountInput)
		want     int
		imported bool
	}{
		{name: "package export", child: "admin.Router", want: 1, imported: true},
		{name: "default alias", child: "admin", want: 1, imported: true},
		{name: "no import", child: "local", want: 0, imported: false},
		{name: "unresolved", child: "admin.Router", mutate: func(input *routerMountInput) { input.bindings[0].ResolutionState = basetypes.ResolutionUnresolved }, imported: true},
		{name: "wrong unit", child: "admin.Router", mutate: func(input *routerMountInput) { input.bindings[0].TargetUnitID = "other" }, imported: true},
		{name: "wrong workspace", child: "admin.Router", mutate: func(input *routerMountInput) { input.nodes[0].WorkspaceID = "other" }, imported: true},
		{name: "duplicate binding", child: "admin.Router", mutate: func(input *routerMountInput) { input.bindings = append(input.bindings, input.bindings[0]) }, imported: true},
		{name: "different export", child: "admin.Missing", imported: true},
		{name: "other framework in imported unit", child: "admin.router", mutate: func(input *routerMountInput) {
			input.exports = nil
			input.node.Meta = map[string]any{basetypes.MetaFramework: basetypes.FrameworkExpress}
			input.nodes[0].Meta = map[string]any{basetypes.MetaFramework: basetypes.FrameworkFastify, basetypes.MetaRouterSymbol: "router", basetypes.MetaRouterScopeID: "factory"}
		}, imported: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			mount := &basetypes.Node{FilePath: "main.go", WorkspaceID: "workspace", ProjectID: ".", RepoPrefix: "repo", ScopeID: "scope"}
			target := *mount
			target.FilePath, target.UnitID = "admin/routes.go", "admin-unit"
			key := routerFactContextKey(&target, "admin.Router", "router")
			input := routerMountInput{node: mount, child: test.child, nodes: []*basetypes.Node{&target}, exports: map[string][]routerContextKey{"Router": {key, key}}, bindings: []graph_store.ImportBinding{{FilePath: mount.FilePath, WorkspaceID: mount.WorkspaceID, ProjectID: mount.ProjectID, RepoPrefix: mount.RepoPrefix, ScopeID: mount.ScopeID, LocalName: "admin", ImportedName: "default", TargetUnitID: target.UnitID, ResolutionState: basetypes.ResolutionResolved}}}
			if test.mutate != nil {
				test.mutate(&input)
			}
			keys, imported := boundRouterMountTargets(input)
			require.Equal(t, test.imported, imported)
			require.Len(t, keys, test.want)
			if test.want == 1 {
				require.Equal(t, key, keys[0])
			}
		})
	}
}

// TestRouterRelationsRejectSiblingScope verifies fallback cannot escape the project or local owner.
func TestRouterRelationsRejectSiblingScope(t *testing.T) {
	key := routerContextKey{workspace: "one", project: ".", repo: "repo", file: "routes.go", scope: "setup", symbol: "router"}
	foreign := key
	foreign.workspace = "two"
	sibling := key
	sibling.scope = "other"
	relations := map[routerContextKey][]routerRelation{foreign: {{prefix: "/wrong"}}, sibling: {{prefix: "/shadowed"}}}
	require.Empty(t, routerRelationsForKey(key, relations))
}
