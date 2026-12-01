package contracts

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// TestRouterContextIncrementalReplacement verifies persisted recomputation after registration changes.
func TestRouterContextIncrementalReplacement(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := incrementalRouterStore(t, backend)
			ctx := t.Context()
			contract := contractNode("route", "http::GET::/users", contractmodel.RoleProvider)
			contract.FilePath = "routes.go"
			meta := contract.Meta[basetypes.MetaContractMeta].(map[string]any)
			meta[basetypes.MetaFramework] = basetypes.FrameworkGin
			meta[basetypes.MetaRouterSymbol] = "api"
			meta[basetypes.MetaRouterScopeID] = "setup"
			meta[basetypes.MetaRouterDiagnostics] = []string{basetypes.RouterDiagnosticUnresolvedHandler}
			event := &basetypes.Node{ID: "event", Kind: basetypes.KindEvent, FilePath: "routes.go", Meta: graphcopy.CloneMeta(meta)}
			event.Meta[basetypes.MetaEventKind] = basetypes.EventKindRoute
			group := routerFactNode("api", "root", "/v1")
			group.Meta[basetypes.MetaRouterResolutionState] = basetypes.RouterResolutionDynamic
			use := &basetypes.Node{ID: "use", Kind: basetypes.KindEvent, FilePath: "routes.go", Meta: (basetypes.RouterFact{
				Framework: basetypes.FrameworkGin, RouterSymbol: "api", ScopeID: "setup", Operation: basetypes.RouterOperationUse,
				Participants: []basetypes.RouteParticipant{{Expression: "auth", Kind: basetypes.RouteParticipantArgument}},
			}).Meta()}
			require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{contract, event, group, use}, nil))
			first := recomputeRouterContract(t, store)
			require.Equal(t, []string{basetypes.RouterDiagnosticUnresolvedHandler, basetypes.RouterDiagnosticDynamicPath}, routeMetadataStrings(first.Meta[basetypes.MetaRouterDiagnostics]))
			require.NotEmpty(t, first.Meta[basetypes.MetaRouteParticipants])

			_, _, err := store.RemoveNodesByIDContext(ctx, []string{group.ID, use.ID})
			require.NoError(t, err)
			removed := recomputeRouterContract(t, store)
			require.Equal(t, "/users", removed.Meta[basetypes.MetaPath])
			require.Equal(t, []string{basetypes.RouterDiagnosticUnresolvedHandler}, routeMetadataStrings(removed.Meta[basetypes.MetaRouterDiagnostics]))
			require.NotContains(t, removed.Meta, basetypes.MetaRouteParticipants)
			require.NotContains(t, removed.Meta, basetypes.MetaRouteParticipantState)
			persisted, err := store.GetNodeContext(ctx, event.ID)
			require.NoError(t, err)
			require.NotContains(t, persisted.Meta, basetypes.MetaRouteParticipants)
			require.NotContains(t, persisted.Meta, basetypes.MetaRouteParticipantState)
			require.Equal(t, []string{basetypes.RouterDiagnosticUnresolvedHandler}, routeMetadataStrings(persisted.Meta[basetypes.MetaRouterDiagnostics]))

			group = routerFactNode("api", "root", "/v2")
			require.NoError(t, store.AddNodeContext(ctx, group))
			require.Equal(t, "/v2/users", recomputeRouterContract(t, store).Meta[basetypes.MetaPath])
			require.Equal(t, "/v2/users", recomputeRouterContract(t, store).Meta[basetypes.MetaPath])
		})
	}
}

// TestGlobalRegistrationRemoval clears stale metadata even when a route has no local router identity.
func TestGlobalRegistrationRemoval(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := incrementalRouterStore(t, backend)
			contract := contractNode("route", "http::GET::/users", contractmodel.RoleProvider)
			meta := contract.Meta[basetypes.MetaContractMeta].(map[string]any)
			meta[basetypes.MetaFramework] = basetypes.FrameworkGin
			global := &basetypes.Node{ID: "global", Kind: basetypes.KindEvent, FilePath: "setup.go", Meta: (basetypes.RouterFact{
				Framework: basetypes.FrameworkGin, Operation: basetypes.RouterOperationGlobal,
				Participants: []basetypes.RouteParticipant{{Expression: "auth", Kind: basetypes.RouteParticipantArgument}},
			}).Meta()}
			foreign := *global
			foreign.ID = "foreign-global"
			foreign.WorkspaceID = "other-workspace"
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{contract, global, &foreign}, nil))
			first := recomputeRouterContract(t, store)
			require.NotEmpty(t, first.Meta[basetypes.MetaRouteParticipants])
			require.Contains(t, routeMetadataStrings(first.Meta[basetypes.MetaRouterDiagnostics]), basetypes.RouterDiagnosticGlobalScopeUnknown)
			_, _, err := store.RemoveNodesByIDContext(t.Context(), []string{global.ID})
			require.NoError(t, err)
			removed := recomputeRouterContract(t, store)
			require.NotContains(t, removed.Meta, basetypes.MetaRouteParticipants)
			require.Empty(t, routeMetadataStrings(removed.Meta[basetypes.MetaRouterDiagnostics]))
			require.NotContains(t, removed.Meta, basetypes.MetaRouteParticipantState)
		})
	}
}

// recomputeRouterContract reloads persisted metadata rather than retaining registry pointers.
func recomputeRouterContract(t *testing.T, store graph_store.Store) contractmodel.Contract {
	t.Helper()
	registry, err := BuildRegistry(t.Context(), store, "")
	require.NoError(t, err)
	_, contextErr := resolveRouterContexts(t.Context(), store, registry, Options{})
	require.NoError(t, contextErr)
	require.Len(t, registry.All(), 1)
	return registry.All()[0]
}

// incrementalRouterStore opens both production backends for the same mutation sequence.
func incrementalRouterStore(t *testing.T, backend string) graph_store.Store {
	t.Helper()
	if backend == "memory" {
		return graph_memory.New()
	}
	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	return store
}
