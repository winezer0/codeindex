package contracts

import (
	"context"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// TestRailsBindingRequiresUniqueScopedAction verifies persisted classification and binding evidence.
func TestRailsBindingRequiresUniqueScopedAction(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*basetypes.Node, *basetypes.Node) []*basetypes.Node
		status basetypes.ContractBindingStatus
	}{
		{"unique", func(_, action *basetypes.Node) []*basetypes.Node { return []*basetypes.Node{action} }, basetypes.ContractBindingResolved},
		{"type identity", func(_, action *basetypes.Node) []*basetypes.Node {
			action.QualName, action.TypeName = "", "UsersController"
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingResolved},
		{"controller file", func(_, action *basetypes.Node) []*basetypes.Node {
			action.QualName, action.FilePath = "", "app/controllers/users_controller.rb"
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingResolved},
		{"foreign candidate and local", func(_, action *basetypes.Node) []*basetypes.Node {
			other := *action
			other.ProjectID, other.ModuleClass = "foreign", basetypes.ModuleDependency
			return []*basetypes.Node{&other, action}
		}, basetypes.ContractBindingResolved},
		{"wrong kind", func(_, action *basetypes.Node) []*basetypes.Node {
			action.Kind = basetypes.KindType
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingNotFound},
		{"wrong action", func(_, action *basetypes.Node) []*basetypes.Node {
			action.Name = "index"
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingNotFound},
		{"ambiguous", func(_, action *basetypes.Node) []*basetypes.Node {
			other := *action
			other.ID = "other-action"
			other.FilePath = "duplicate/users_controller.rb"
			other.ModuleClass = basetypes.ModuleDependency
			return []*basetypes.Node{&other, action}
		}, basetypes.ContractBindingAmbiguous},
		{"workspace", func(_, action *basetypes.Node) []*basetypes.Node {
			action.WorkspaceID = "other"
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingNotFound},
		{"repo", func(_, action *basetypes.Node) []*basetypes.Node {
			action.RepoPrefix = "other"
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingNotFound},
		{"project", func(_, action *basetypes.Node) []*basetypes.Node {
			action.ProjectID = "other"
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingNotFound},
		{"missing scope", func(route, action *basetypes.Node) []*basetypes.Node {
			route.ScopeID = ""
			action.ScopeID = ""
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingNotFound},
		{"similar controller", func(_, action *basetypes.Node) []*basetypes.Node {
			action.QualName = "OtherUsersController.show"
			action.FilePath = "other_users_controller.rb"
			return []*basetypes.Node{action}
		}, basetypes.ContractBindingNotFound},
		{"no action", func(_, _ *basetypes.Node) []*basetypes.Node { return nil }, basetypes.ContractBindingNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := contractNode("route", "http::GET::/users", contractmodel.RoleProvider)
			route.WorkspaceID, route.RepoPrefix, route.ProjectID, route.ScopeID = "ws", "repo", "project", "scope"
			route.Meta[basetypes.MetaContractMeta] = map[string]any{basetypes.MetaController: "users", basetypes.MetaAction: "show"}
			route.Meta[basetypes.MetaRouterDiagnostics] = []string{basetypes.RouterDiagnosticAmbiguousHandler}
			route.Meta[basetypes.MetaRouterCandidateIDs] = []string{"stale-candidate"}
			action := &basetypes.Node{ID: "action", Kind: basetypes.KindMethod, Name: "show", QualName: "UsersController.show",
				WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope", ModuleClass: basetypes.ModuleLocalProject}
			nodes := append([]*basetypes.Node{route}, tt.mutate(route, action)...)
			for _, node := range nodes {
				if node.ScopeID != "" {
					var err error
					node.ScopeID, err = scope.BuildScopeID(node.WorkspaceID, node.RepoPrefix, node.ProjectID)
					require.NoError(t, err)
				}
				node.InitNodeID()
			}
			store := newContractTestStore(nodes, nil)
			ctx := context.Background()
			for i := 0; i < 2; i++ {
				_, err := Resolve(store, Options{Context: ctx})
				require.NoError(t, err)
			}
			got := graph_testutil.Node(t, ctx, store, route.ID)
			require.Equal(t, string(tt.status), got.Meta[basetypes.MetaContractBindingStatus])
			if tt.status == basetypes.ContractBindingResolved {
				require.Equal(t, action.ID, got.Meta[basetypes.MetaSymbolID])
				require.Equal(t, basetypes.ModuleLocalProject, got.ModuleClass)
				require.NotContains(t, got.Meta, basetypes.MetaRouterDiagnostics)
				require.NotContains(t, got.Meta, basetypes.MetaRouterCandidateIDs)
				require.NotNil(t, findEdge(graph_testutil.AllEdges(t, ctx, store), action.ID, route.ID, basetypes.EdgeProvides))
				return
			}
			require.Empty(t, got.Meta[basetypes.MetaSymbolID])
			require.Equal(t, basetypes.ModuleUnknown, got.ModuleClass)
			require.Empty(t, graph_testutil.AllEdges(t, ctx, store))
			if tt.status == basetypes.ContractBindingAmbiguous {
				ids := []string{nodes[1].ID, nodes[2].ID}
				sort.Strings(ids)
				require.Equal(t, ids, got.Meta[basetypes.MetaRouterCandidateIDs])
			}
		})
	}
}

// TestRouteProviderBindingIsolatesProjects prevents inheritance from a sibling module's handler.
func TestRouteProviderBindingIsolatesProjects(t *testing.T) {
	for _, candidateByID := range []bool{false, true} {
		t.Run(map[bool]string{true: "explicit ID", false: "handler name"}[candidateByID], func(t *testing.T) {
			route := contractNode("route", "http::GET::/users", contractmodel.RoleProvider)
			route.WorkspaceID, route.RepoPrefix, route.ProjectID = "ws", "repo", "api"
			foreign := &basetypes.Node{Kind: basetypes.KindFunction, Name: "handler", QualName: "handler", WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "sibling", ModuleClass: basetypes.ModuleDependency}
			for _, node := range []*basetypes.Node{route, foreign} {
				var err error
				node.ScopeID, err = scope.BuildScopeID(node.WorkspaceID, node.RepoPrefix, node.ProjectID)
				require.NoError(t, err)
				node.InitNodeID()
			}
			candidate := foreign.Name
			if candidateByID {
				candidate = foreign.ID
			}
			route.Meta[basetypes.MetaContractMeta] = map[string]any{basetypes.MetaRouteHandlers: []string{candidate}}
			store := newContractTestStore([]*basetypes.Node{route, foreign}, nil)
			ctx := context.Background()
			_, err := Resolve(store, Options{Context: ctx})
			require.NoError(t, err)
			got := graph_testutil.Node(t, ctx, store, route.ID)
			require.Empty(t, got.Meta[basetypes.MetaSymbolID])
			require.Equal(t, basetypes.ModuleUnknown, got.ModuleClass)
			require.Empty(t, graph_testutil.AllEdges(t, ctx, store))
		})
	}
}
