package contracts

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/codeindex/separser/synthesis"
	"github.com/winezer0/parser/basetypes"
	parsergraphrelations "github.com/winezer0/parser/graphrelations"
	parserphp "github.com/winezer0/parser/languages/php"
)

func mustResolveAll(t *testing.T, r *resolver.Resolver) int {
	t.Helper()
	run, err := r.ResolveAllResult(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return run.Resolved
}

// TestRouteProvidesRemainIdempotentAcrossPipelineStages verifies repeated parser, synthesis, and resolver passes.
func TestRouteProvidesRemainIdempotentAcrossPipelineStages(t *testing.T) {
	ctx := context.Background()
	parserResult := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{
			{ID: "handler", Kind: basetypes.KindFunction, Name: "handler", FilePath: "routes.go"},
			{ID: "route-event", Kind: basetypes.KindEvent, FilePath: "routes.go", Meta: map[string]any{
				basetypes.MetaEventKind:     basetypes.EventKindRoute,
				basetypes.MetaRouteHandlers: []string{"handler"},
			}},
		},
	}
	parsergraphrelations.EnsureRouteProvides(parserResult)
	parsergraphrelations.EnsureRouteProvides(parserResult)
	require.Len(t, parserResult.Edges, 1)
	contract := contractmodel.Contract{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "routes.go", Language: basetypes.LanguageGo, Line: 3, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}
	synthesisResult := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{ID: "handler", Kind: basetypes.KindFunction}}}
	synthesis.Append(synthesisResult, []contractmodel.Contract{contract})
	synthesis.Append(synthesisResult, []contractmodel.Contract{contract})
	require.Len(t, synthesisResult.Nodes, 2)
	require.Len(t, synthesisResult.Edges, 1)
	store := newContractTestStore(synthesisResult.Nodes, synthesisResult.Edges)
	for i := 0; i < 2; i++ {
		_, err := Resolve(store, Options{Context: ctx})
		require.NoError(t, err)
	}
	providesByTarget := make(map[string]int)
	for _, edge := range graph_testutil.AllEdges(t, ctx, store) {
		if edge != nil && edge.Kind == basetypes.EdgeProvides && edge.From == "handler" {
			providesByTarget[edge.To]++
		}
	}
	var contractID string
	for _, node := range synthesisResult.Nodes {
		if node.Kind == basetypes.KindContract {
			contractID = node.ID
		}
	}
	require.Equal(t, 1, providesByTarget[contractID])
}
func TestHandlerProvideBindingDoesNotConfuseDifferentContracts(t *testing.T) {
	ctx := context.Background()
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handler", FilePath: "routes.go"}
	first := contractNode("route-a", "http::GET::/a", contractmodel.RoleProvider)
	second := contractNode("route-b", "http::GET::/b", contractmodel.RoleProvider)
	store := newContractTestStore([]*basetypes.Node{handler, first, second}, []*basetypes.Edge{{
		From: handler.ID, To: first.ID, Kind: basetypes.EdgeProvides,
	}})
	require.NoError(t, addHandlerProvideEdge(ctx, store, handler, second))
	edges := graph_testutil.AllEdges(t, ctx, store)
	require.NotNil(t, findEdge(edges, handler.ID, first.ID, basetypes.EdgeProvides))
	require.NotNil(t, findEdge(edges, handler.ID, second.ID, basetypes.EdgeProvides))
}

// TestResolveThinkPHPHandlerAcrossFiles verifies qualified controller action binding.
func TestResolveThinkPHPHandlerAcrossFiles(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"route/app.php":                     `<?php \think\facade\Route::get('users/:id', [UserController::class, 'show']);`,
		"app/controller/UserController.php": `<?php class UserController { public function show() {} }`,
	}
	store := graph_memory.New()
	for filePath, source := range files {
		result, err := parserphp.NewPHPExtractor().Extract(filePath, []byte(source), nil)
		require.NoError(t, err)
		graph_testutil.MaterializeParserNodes(result.Nodes)
		require.NoError(t, store.AddBatchContext(ctx, result.Nodes, result.Edges))
		for _, contract := range synthesis.ExtractFile(ctx, synthesis.Input{FilePath: filePath, Source: []byte(source), Language: basetypes.LanguagePHP, Nodes: result.Nodes, Edges: result.Edges}, nil) {
			node := contractNode(contractmodel.ContractNodeID(contract), contract.ID, contract.Role)
			node.FilePath, node.Language, node.Meta[basetypes.MetaContractMeta] = contract.FilePath, basetypes.LanguagePHP, contract.Meta
			require.NoError(t, store.AddNodeContext(ctx, node))
		}
	}
	_, err := Resolve(store, Options{Context: ctx})
	require.NoError(t, err)
	for _, node := range graph_testutil.AllNodes(t, ctx, store) {
		if node.Kind == basetypes.KindContract && node.Meta[basetypes.MetaContractID] == "http::GET::/users/{p1}" {
			require.NotEmpty(t, node.Meta[basetypes.MetaSymbolID])
			return
		}
	}
	t.Fatal("missing ThinkPHP contract")
}
func TestBuildRegistry_UsesCanonicalContractIDAndScopedEdgeSymbol(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{ID: "handler", Kind: basetypes.KindFunction}}}
	synthesis.Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Line: 3, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})
	var contract *basetypes.Node
	for _, node := range result.Nodes {
		if node.Kind == basetypes.KindContract {
			contract = node
		}
	}
	contract.ID = "scoped-contract-node"
	result.Nodes = append(result.Nodes, &basetypes.Node{ID: "scoped-handler", Kind: basetypes.KindFunction})
	result.Edges[0].From = "scoped-handler"
	result.Edges[0].To = "scoped-contract-node"
	store := newContractTestStore(result.Nodes, result.Edges)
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
	store := newContractTestStore(nodes, edges)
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
	store := newContractTestStore([]*basetypes.Node{node}, []*basetypes.Edge{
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
	store := newContractTestStore([]*basetypes.Node{provider, consumer}, []*basetypes.Edge{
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
	route.WorkspaceID, route.RepoPrefix, route.ProjectID = "ws", "repo", "project"
	scopeID, err := scope.BuildScopeID(route.WorkspaceID, route.RepoPrefix, route.ProjectID)
	require.NoError(t, err)
	route.ScopeID = scopeID
	route.Meta[basetypes.MetaSymbolID] = ""
	route.Meta[basetypes.MetaContractMeta] = map[string]any{
		basetypes.MetaPath:       "/users/{p1}",
		basetypes.MetaMethod:     "GET",
		basetypes.MetaController: "users",
		basetypes.MetaAction:     "show",
	}
	action := &basetypes.Node{
		ID: "UsersController.show", Kind: basetypes.KindMethod, Name: "show",
		ScopeID: scopeID, WorkspaceID: route.WorkspaceID, RepoPrefix: route.RepoPrefix, ProjectID: route.ProjectID,
		QualName: "UsersController.show", FilePath: "app/controllers/users_controller.rb",
	}
	route.InitNodeID()
	action.InitNodeID()
	store := newContractTestStore([]*basetypes.Node{route, action}, nil)
	_, err = Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)
	route = graph_testutil.Node(t, context.Background(), store, route.ID)
	require.Equal(t, action.ID, route.Meta[basetypes.MetaSymbolID])
	require.NotNil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), action.ID, route.ID, basetypes.EdgeProvides))
}
func TestResolve_BindsResolvedRouteDispatchToProvider(t *testing.T) {
	route := contractNode("route-contract", "http::GET::/users", contractmodel.RoleProvider)
	route.Meta[basetypes.MetaSymbolID] = ""
	route.Meta[basetypes.MetaContractMeta] = map[string]any{basetypes.MetaRouteHandlers: []string{"GetUsers"}}
	route.Meta[basetypes.MetaContractBindingStatus] = string(basetypes.ContractBindingInvalid)
	route.Meta[basetypes.MetaContractBindingReason] = "missing_symbol_id"
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "GetUsers", FilePath: "handlers.go", ModuleClass: basetypes.ModuleLocalProject}
	store := newContractTestStore([]*basetypes.Node{route, handler}, nil)
	_, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)
	route = graph_testutil.Node(t, context.Background(), store, route.ID)
	require.Equal(t, handler.ID, route.Meta[basetypes.MetaSymbolID])
	require.Equal(t, handler.ModuleClass, route.ModuleClass)
	require.Equal(t, string(basetypes.ContractBindingResolved), route.Meta[basetypes.MetaContractBindingStatus])
	require.NotContains(t, route.Meta, basetypes.MetaContractBindingReason)
	require.NotNil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), handler.ID, route.ID, basetypes.EdgeProvides))
}

// TestResolveRouteProvidesIsIdempotentAcrossIncrementalCrossFilePasses verifies
// that adding a handler after an unresolved pass still materializes one Provides edge.
func TestResolveRouteProvidesIsIdempotentAcrossIncrementalCrossFilePasses(t *testing.T) {
	ctx := context.Background()
	route := contractNode("route-contract", "http::GET::/users", contractmodel.RoleProvider)
	route.FilePath = "routes.go"
	route.Meta[basetypes.MetaSymbolID] = ""
	route.Meta[basetypes.MetaContractMeta] = map[string]any{
		basetypes.MetaRouteHandlers: []string{"GetUsers"},
	}
	store := graph_memory.New()
	require.NoError(t, store.AddNodeContext(ctx, route))
	_, err := Resolve(store, Options{Context: ctx})
	require.NoError(t, err)
	require.Empty(t, graph_testutil.AllEdges(t, ctx, store))
	handler := &basetypes.Node{
		ID: "handler", Kind: basetypes.KindFunction, Name: "GetUsers", FilePath: "handlers.go",
	}
	require.NoError(t, store.AddNodeContext(ctx, handler))
	for i := 0; i < 2; i++ {
		_, err = Resolve(store, Options{Context: ctx})
		require.NoError(t, err)
	}
	var provides int
	for _, edge := range graph_testutil.AllEdges(t, ctx, store) {
		if edge != nil && edge.From == handler.ID && edge.To == route.ID && edge.Kind == basetypes.EdgeProvides {
			binding, exists := basetypes.FrameworkBindingFromMeta(edge.Meta)
			require.True(t, exists)
			require.True(t, binding.Valid())
			require.NotEmpty(t, binding.RegistrationID)
			require.NotEmpty(t, binding.DispatchID)
			provides++
		}
	}
	require.Equal(t, 1, provides)
}
func TestResolve_PromotesCandidateAfterUniqueHandlerBinding(t *testing.T) {
	route := contractNode("route-contract", "http::GET::/users", contractmodel.RoleProvider)
	route.Meta[basetypes.MetaSymbolID] = ""
	route.Meta[basetypes.MetaContractMeta] = map[string]any{
		basetypes.MetaRouteHandlers:         []string{"GetUsers"},
		basetypes.MetaRouterResolutionState: basetypes.RouterResolutionCandidate,
	}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "GetUsers", FilePath: "handlers.go"}
	store := newContractTestStore([]*basetypes.Node{route, handler}, nil)
	_, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)
	route = graph_testutil.Node(t, context.Background(), store, route.ID)
	meta := route.Meta[basetypes.MetaContractMeta].(map[string]any)
	require.Equal(t, basetypes.RouterResolutionResolved, meta[basetypes.MetaRouterResolutionState])
}
func TestResolve_DoesNotBindAmbiguousRouteHandlers(t *testing.T) {
	route := contractNode("route-contract", "http::GET::/users", contractmodel.RoleProvider)
	route.Meta[basetypes.MetaSymbolID] = "stale-handler"
	route.Meta[basetypes.MetaContractMeta] = map[string]any{
		basetypes.MetaRouteHandlers: []string{"Authenticate", "GetUsers"},
	}
	auth := &basetypes.Node{ID: "auth", Kind: basetypes.KindFunction, Name: "Authenticate", FilePath: "handlers.go"}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "GetUsers", FilePath: "handlers.go"}
	store := newContractTestStore([]*basetypes.Node{route, auth, handler}, nil)
	_, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)
	route = graph_testutil.Node(t, context.Background(), store, route.ID)
	require.Empty(t, route.Meta[basetypes.MetaSymbolID])
	require.Equal(t, []string{basetypes.RouterDiagnosticAmbiguousHandler}, route.Meta[basetypes.MetaRouterDiagnostics])
	require.ElementsMatch(t, []string{auth.ID, handler.ID}, route.Meta[basetypes.MetaRouterCandidateIDs])
	edges := graph_testutil.AllEdges(t, context.Background(), store)
	require.Nil(t, findEdge(edges, auth.ID, route.ID, basetypes.EdgeProvides))
	require.Nil(t, findEdge(edges, handler.ID, route.ID, basetypes.EdgeProvides))
}
func TestResolve_ResolvesUNRSRouteDispatchAndMaterializesProvider(t *testing.T) {
	route := contractNode("route-contract", "http::GET::/users", contractmodel.RoleProvider)
	route.PkgName = "repo"
	route.Meta[basetypes.MetaContractMeta] = map[string]any{basetypes.MetaRouteHandlers: []string{"GetUsers"}}
	handler := &basetypes.Node{
		ID: "handler", Kind: basetypes.KindFunction, Name: "GetUsers",
		FilePath: "handlers.go", PkgName: "repo", Language: basetypes.LanguageGo,
	}
	store := graph_memory.New()
	store.AddBatchContext(context.Background(), []*basetypes.Node{route, handler}, nil)
	resolved := mustResolveAll(t, resolver.New(store))
	require.Equal(t, 0, resolved)
	_, err := Resolve(store, Options{Context: context.Background()})
	require.NoError(t, err)
	require.Equal(t, handler.ID, graph_testutil.Node(t, context.Background(), store, route.ID).Meta[basetypes.MetaSymbolID])
	require.NotNil(t, findEdge(graph_testutil.AllEdges(t, context.Background(), store), handler.ID, route.ID, basetypes.EdgeProvides))
}
func contractNode(id string, contractID string, role contractmodel.Role) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: basetypes.KindContract, Name: contractID, FilePath: "app.go",
		Meta: map[string]any{
			basetypes.MetaContractID:   contractID,
			basetypes.MetaContractType: string(contractmodel.ContractHTTP),
			basetypes.MetaRole:         string(role),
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
