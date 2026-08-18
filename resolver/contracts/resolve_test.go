package contracts

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/codeindex/separser/synthesis"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func mustResolveAll(t *testing.T, r *resolver.Resolver) int {
	t.Helper()
	got, err := r.ResolveAll()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestBuildRegistry_UsesCanonicalContractIDAndScopedEdgeSymbol(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	synthesis.Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Line: 3, Confidence: 0.9,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})
	result.Nodes[0].ID = "scoped-contract-node"
	result.Edges[0].From = "scoped-handler"
	result.Edges[0].To = "scoped-contract-node"
	store := memstore.NewMemoryStore(result.Nodes, result.Edges)

	reg, err := BuildRegistry(context.Background(), store, "")
	require.NoError(t, err)
	all := reg.All()

	require.Len(t, all, 1)
	require.Equal(t, "http::GET::/users", all[0].ID)
	require.Equal(t, "scoped-handler", all[0].SymbolID)
	require.Equal(t, contractmodel.RoleProvider, all[0].Role)
}

func TestResolve_WritesContractMatchEdge(t *testing.T) {
	nodes := []*basetypes.Node{
		contractNode("provider-contract", "http::GET::/users", contractmodel.RoleProvider),
		contractNode("consumer-contract", "http::GET::/users", contractmodel.RoleConsumer),
	}
	edges := []*basetypes.Edge{
		{From: "provider-symbol", To: "provider-contract", Kind: basetypes.EdgeProvides},
		{From: "consumer-symbol", To: "consumer-contract", Kind: basetypes.EdgeConsumes},
	}
	store := memstore.NewMemoryStore(nodes, edges)

	result, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)

	require.Len(t, result.Matched, 1)
	require.NotNil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), "consumer-contract", "provider-contract", basetypes.EdgeMatches))
	require.Nil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), "provider-symbol", "consumer-symbol", basetypes.EdgeProvides))
}

func TestBuildRegistry_PreservesScopeAndContextMeta(t *testing.T) {
	node := contractNode("provider-contract", "http::GET::/users", contractmodel.RoleProvider)
	node.RepoPrefix = "repo-a"
	node.WorkspaceID = "ws-1"
	node.ProjectID = "project-a"
	node.PkgName = "example/app"
	node.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaModuleName] = "example/app"
	node.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaWorkspaceID] = "ws-1"
	store := memstore.NewMemoryStore([]*basetypes.Node{node}, []*basetypes.Edge{
		{From: "provider-symbol", To: "provider-contract", Kind: basetypes.EdgeProvides},
	})

	reg, err := BuildRegistry(context.Background(), store, "repo-a")
	require.NoError(t, err)
	got, ok := contractByID(reg.All(), "http::GET::/users")

	require.True(t, ok)
	require.Equal(t, "repo-a", got.RepoPrefix)
	require.Equal(t, "ws-1", got.WorkspaceID)
	require.Equal(t, "project-a", got.ProjectID)
	require.Equal(t, "example/app", got.PkgName)
	require.Equal(t, "example/app", got.Meta[basetypes.MetaModuleName])
	require.Equal(t, "ws-1", got.Meta[basetypes.MetaWorkspaceID])
}

func TestResolve_DoesNotMatchDifferentProjects(t *testing.T) {
	provider := contractNode("provider-contract", "http::GET::/users", contractmodel.RoleProvider)
	provider.WorkspaceID = "ws-1"
	provider.ProjectID = "project-a"
	consumer := contractNode("consumer-contract", "http::GET::/users", contractmodel.RoleConsumer)
	consumer.WorkspaceID = "ws-1"
	consumer.ProjectID = "project-b"
	store := memstore.NewMemoryStore([]*basetypes.Node{provider, consumer}, []*basetypes.Edge{
		{From: "provider-symbol", To: "provider-contract", Kind: basetypes.EdgeProvides},
		{From: "consumer-symbol", To: "consumer-contract", Kind: basetypes.EdgeConsumes},
	})

	result, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)

	require.Empty(t, result.Matched)
	require.Nil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), "consumer-contract", "provider-contract", basetypes.EdgeMatches))
}

func TestResolve_BindsRailsHandlerSymbol(t *testing.T) {
	route := contractNode("route-contract", "http::GET::/users/{p1}", contractmodel.RoleProvider)
	route.Meta[basetypes.MetaSymbolID] = ""
	route.Meta[basetypes.MetaContractMeta] = map[string]any{
		basetypes.MetaPath:       "/users/{p1}",
		basetypes.MetaMethod:     "GET",
		basetypes.MetaController: "users",
		basetypes.MetaAction:     "show",
	}
	action := &basetypes.Node{
		ID: "UsersController.show", Kind: basetypes.KindMethod, Name: "show",
		QualName: "UsersController.show", FilePath: "app/controllers/users_controller.rb",
	}
	store := memstore.NewMemoryStore([]*basetypes.Node{route, action}, nil)

	_, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)

	require.Equal(t, "UsersController.show", route.Meta[basetypes.MetaSymbolID])
	require.NotNil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), "UsersController.show", "route-contract", basetypes.EdgeProvides))
}

func TestResolve_BindsResolvedRouteDispatchToProvider(t *testing.T) {
	route := contractNode("route-contract", "http::GET::/users", contractmodel.RoleProvider)
	route.Meta[basetypes.MetaSymbolID] = ""
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "GetUsers", FilePath: "handlers.go"}
	store := memstore.NewMemoryStore([]*basetypes.Node{route, handler}, []*basetypes.Edge{
		{From: route.ID, To: handler.ID, Kind: basetypes.EdgeRouteDispatches, Confidence: 0.75},
	})

	_, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)

	require.Equal(t, handler.ID, route.Meta[basetypes.MetaSymbolID])
	require.NotNil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), handler.ID, route.ID, basetypes.EdgeProvides))
}

func TestResolve_ResolvesUNRSRouteDispatchAndMaterializesProvider(t *testing.T) {
	route := contractNode("route-contract", "http::GET::/users", contractmodel.RoleProvider)
	route.PkgName = "repo"
	handler := &basetypes.Node{
		ID: "handler", Kind: basetypes.KindFunction, Name: "GetUsers",
		FilePath: "handlers.go", PkgName: "repo", Language: basetypes.LanguageGo,
	}
	target := basetypes.ToNode{
		Name: "GetUsers", Language: basetypes.LanguageGo,
		NodeKind: basetypes.KindFunction, IsResolved: false,
	}.ToNodeID()
	store := graph_memory.New()
	store.AddBatchContext(context.Background(), []*basetypes.Node{route, handler}, []*basetypes.Edge{
		{From: route.ID, To: target, Kind: basetypes.EdgeRouteDispatches, SourceFile: "routes.go"},
	})

	resolved := mustResolveAll(t, resolver.New(store))
	require.Equal(t, 1, resolved)
	require.Equal(t, handler.ID, graph_testutil.AllEdges(t, context.Background(), store)[0].To)

	_, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)
	require.Equal(t, handler.ID, graph_testutil.Node(t, context.Background(), store, route.ID).Meta[basetypes.MetaSymbolID])
	require.NotNil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), handler.ID, route.ID, basetypes.EdgeProvides))
}

func contractNode(id string, contractID string, role contractmodel.Role) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: basetypes.KindContract, Name: contractID, FilePath: "app.go",
		Meta: map[string]any{
			basetypes.MetaContractID: contractID,
			basetypes.MetaType:       string(contractmodel.ContractHTTP),
			basetypes.MetaRole:       string(role),
			basetypes.MetaContractMeta: map[string]any{
				basetypes.MetaPath:   "/users",
				basetypes.MetaMethod: "GET",
			},
		},
	}
}

func findEdge(edges []*basetypes.Edge, from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, e := range edges {
		if e != nil && e.From == from && e.To == to && e.Kind == kind {
			return e
		}
	}
	return nil
}
