package synthesis

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func TestExtractFile_FromParserRouteEvent(t *testing.T) {
	symbol := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handler", FilePath: "app.go", StartLine: 1, EndLine: 10}
	event := &basetypes.Node{
		ID: "event-route", Kind: basetypes.KindEvent, Name: "GET /users",
		FilePath: "app.go", StartLine: 3,
		Meta: map[string]any{
			basetypes.MetaEventKind:     basetypes.EventKindRoute,
			basetypes.MetaPath:          "/users",
			basetypes.MetaHTTPMethod:    "GET",
			basetypes.MetaFramework:     basetypes.FrameworkGin,
			basetypes.MetaRouteHandlers: []string{"handler"},
		},
	}
	edge := &basetypes.Edge{From: "handler", To: "event-route", Kind: basetypes.EdgeEmits}
	got := ExtractFile(context.Background(), Input{
		FilePath: "app.go",
		Source: []byte(`
package main`),
		Language: basetypes.LanguageGo,
		Nodes:    []*basetypes.Node{symbol, event},
		Edges:    []*basetypes.Edge{edge},
	}, nil)
	require.NotEmpty(t, got)
	require.Equal(t, contractmodel.ContractHTTP, got[0].Type)
	require.Equal(t, contractmodel.RoleProvider, got[0].Role)
	require.Equal(t, basetypes.LanguageGo, got[0].Language)
	require.Equal(t, "handler", got[0].SymbolID)
	require.Equal(t, "http::GET::/users", got[0].ID)
	require.Equal(t, 3, got[0].Line)
}

func TestFromParserEvents_SupplementsMissingRouteLineFromRegistrationEdge(t *testing.T) {
	event := &basetypes.Node{
		ID: "event-route", Kind: basetypes.KindEvent, Name: "GET /users", FilePath: "app.go",
		Meta: map[string]any{
			basetypes.MetaEventKind:  basetypes.EventKindRoute,
			basetypes.MetaPath:       "/users",
			basetypes.MetaHTTPMethod: "GET",
		},
	}
	contracts := fromParserEvents(Input{
		FilePath: "app.go",
		Nodes:    []*basetypes.Node{event},
		Edges: []*basetypes.Edge{{
			From: "register", To: event.ID, Kind: basetypes.EdgeDefines, Line: 7,
		}},
	})
	require.Len(t, contracts, 1)
	require.Equal(t, 7, contracts[0].Line)
}

func TestFromParserEvents_TopicRolesComeFromFactEdges(t *testing.T) {
	event := &basetypes.Node{
		ID: "orders-event", Kind: basetypes.KindEvent, Name: "orders.created", FilePath: "events.go",
		Meta: map[string]any{
			basetypes.MetaEventKind: basetypes.EventKindPubSub,
			basetypes.MetaTopic:     "orders.created",
			basetypes.MetaTransport: "kafka",
		},
	}
	contracts := fromParserEvents(Input{
		FilePath: "events.go",
		Nodes:    []*basetypes.Node{event},
		Edges: []*basetypes.Edge{
			{From: "publisher", To: event.ID, Kind: basetypes.EdgeEmits, Line: 10, Origin: basetypes.OriginASTInferred,
				Meta: map[string]any{basetypes.MetaMethod: "Publish", basetypes.MetaTransport: "kafka"}},
			{From: "subscriber", To: event.ID, Kind: basetypes.EdgeListensOn, Line: 20, Origin: basetypes.OriginASTInferred,
				Meta: map[string]any{basetypes.MetaMethod: "Subscribe", basetypes.MetaTransport: "kafka"}},
		},
	})
	require.Len(t, contracts, 2)
	byRole := make(map[contractmodel.Role]contractmodel.Contract, len(contracts))
	for _, contract := range contracts {
		byRole[contract.Role] = contract
		require.Equal(t, "topic::kafka::orders.created", contract.ID)
	}
	require.Equal(t, "publisher", byRole[contractmodel.RoleProvider].SymbolID)
	require.Equal(t, 10, byRole[contractmodel.RoleProvider].Line)
	require.Equal(t, "subscriber", byRole[contractmodel.RoleConsumer].SymbolID)
	require.Equal(t, 20, byRole[contractmodel.RoleConsumer].Line)

	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{
		{ID: "publisher", Kind: basetypes.KindFunction},
		{ID: "subscriber", Kind: basetypes.KindFunction},
	}}
	Append(result, contracts)
	require.Len(t, result.Edges, 2)
	require.Equal(t, basetypes.EdgeProvides, result.Edges[0].Kind)
	require.Equal(t, basetypes.EdgeConsumes, result.Edges[1].Kind)
}
func TestExtractFile_RouteEventUsesHandlerMetadata(t *testing.T) {
	registration := &basetypes.Node{ID: "register", Kind: basetypes.KindFunction, Name: "Register", FilePath: "app.go", StartLine: 1, EndLine: 10}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "getUsers", FilePath: "app.go", StartLine: 12, EndLine: 15}
	event := &basetypes.Node{
		ID: "event-route", Kind: basetypes.KindEvent, Name: "GET /users", FilePath: "app.go", StartLine: 3,
		Meta: map[string]any{
			basetypes.MetaEventKind:     basetypes.EventKindRoute,
			basetypes.MetaPath:          "/users",
			basetypes.MetaHTTPMethod:    "GET",
			basetypes.MetaFramework:     basetypes.FrameworkGin,
			basetypes.MetaRouteHandlers: []string{"getUsers"},
		},
	}
	got := ExtractFile(context.Background(), Input{
		FilePath: "app.go",
		Source:   []byte("package main"),
		Language: basetypes.LanguageGo,
		Nodes:    []*basetypes.Node{registration, handler, event},
		Edges:    []*basetypes.Edge{{From: registration.ID, To: event.ID, Kind: basetypes.EdgeEmits}},
	}, nil)
	require.NotEmpty(t, got)
	require.Equal(t, handler.ID, got[0].SymbolID)
}
func TestExtractFile_RouteEventDoesNotFallbackToRegistration(t *testing.T) {
	registration := &basetypes.Node{ID: "register", Kind: basetypes.KindFunction, Name: "Register", FilePath: "app.go", StartLine: 1, EndLine: 10}
	event := &basetypes.Node{
		ID: "event-route", Kind: basetypes.KindEvent, Name: "GET /users", FilePath: "app.go", StartLine: 3,
		Meta: map[string]any{
			basetypes.MetaEventKind:     basetypes.EventKindRoute,
			basetypes.MetaPath:          "/users",
			basetypes.MetaHTTPMethod:    "GET",
			basetypes.MetaFramework:     basetypes.FrameworkGin,
			basetypes.MetaRouteHandlers: []string{"external.GetUsers"},
		},
	}
	got := ExtractFile(context.Background(), Input{
		FilePath: "app.go",
		Source:   []byte("package main"),
		Language: basetypes.LanguageGo,
		Nodes:    []*basetypes.Node{registration, event},
		Edges:    []*basetypes.Edge{{From: registration.ID, To: event.ID, Kind: basetypes.EdgeEmits}},
	}, nil)
	require.NotEmpty(t, got)
	require.Empty(t, got[0].SymbolID)
}
func TestFromParserEvents_PrefersProvidesAndRejectsRegistrationFallback(t *testing.T) {
	providerEvent := &basetypes.Node{
		ID: "provider-route", Kind: basetypes.KindEvent, FilePath: "routes.kt", StartLine: 4,
		Language: basetypes.LanguageKotlin,
		Meta: map[string]any{
			basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaPath: "/users",
			basetypes.MetaHTTPMethod: "GET", basetypes.MetaFramework: basetypes.FrameworkKtor,
		},
	}
	registration := &basetypes.Node{ID: "register", Kind: basetypes.KindFunction, Name: "module"}
	provider := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handler"}
	contracts := fromParserEvents(Input{
		FilePath: "routes.kt",
		Nodes:    []*basetypes.Node{providerEvent, registration, provider},
		Edges: []*basetypes.Edge{
			{From: registration.ID, To: providerEvent.ID, Kind: basetypes.EdgeEmits},
			{From: provider.ID, To: providerEvent.ID, Kind: basetypes.EdgeProvides},
		},
	})
	require.Len(t, contracts, 1)
	require.Equal(t, provider.ID, contracts[0].SymbolID)
	providerEvent.Meta[basetypes.MetaFramework] = basetypes.FrameworkKtor
	providerEvent.ID = "handlerless-route"
	contracts = fromParserEvents(Input{
		FilePath: "routes.kt",
		Nodes:    []*basetypes.Node{providerEvent, registration},
		Edges:    []*basetypes.Edge{{From: registration.ID, To: providerEvent.ID, Kind: basetypes.EdgeEmits}},
	})
	require.Len(t, contracts, 1)
	require.Empty(t, contracts[0].SymbolID)
}
func TestFromParserEvents_PreservesMultipleRouteHandlers(t *testing.T) {
	event := &basetypes.Node{
		ID: "route", Kind: basetypes.KindEvent, FilePath: "routes.go", StartLine: 3,
		Meta: map[string]any{
			basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaPath: "/users",
			basetypes.MetaHTTPMethod: "GET", basetypes.MetaFramework: basetypes.FrameworkGin,
			basetypes.MetaRouteHandlers: []string{"auth", "getUsers"},
		},
	}
	contracts := fromParserEvents(Input{
		FilePath: "routes.go",
		Nodes: []*basetypes.Node{
			event,
			{ID: "auth", Kind: basetypes.KindFunction, Name: "auth"},
			{ID: "get-users", Kind: basetypes.KindFunction, Name: "getUsers"},
		},
		Edges: []*basetypes.Edge{{From: "register", To: event.ID, Kind: basetypes.EdgeEmits}},
	})
	require.Len(t, contracts, 1)
	require.Empty(t, contracts[0].SymbolID)
	result := &basetypes.ExtractionResult{}
	Append(result, contracts)
	require.Empty(t, result.Edges)
	require.ElementsMatch(t, []string{"auth", "getUsers"}, result.Nodes[0].Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaRouteHandlers])
}
func TestFromParserEvents_PreservesAmbiguousProvidesAsCandidates(t *testing.T) {
	event := &basetypes.Node{
		ID: "route", Kind: basetypes.KindEvent, FilePath: "routes.go", StartLine: 3,
		Meta: map[string]any{
			basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaPath: "/users",
			basetypes.MetaHTTPMethod: "GET", basetypes.MetaFramework: basetypes.FrameworkGin,
		},
	}
	contracts := fromParserEvents(Input{
		FilePath: "routes.go",
		Nodes:    []*basetypes.Node{event},
		Edges: []*basetypes.Edge{
			{From: "auth", To: event.ID, Kind: basetypes.EdgeProvides},
			{From: "get-users", To: event.ID, Kind: basetypes.EdgeProvides},
		},
	})
	require.Len(t, contracts, 1)
	require.Empty(t, contracts[0].SymbolID)
	require.Equal(t, []string{basetypes.RouterDiagnosticAmbiguousHandler}, contracts[0].Meta[basetypes.MetaRouterDiagnostics])
	require.ElementsMatch(t, []string{"auth", "get-users"}, contracts[0].Meta[basetypes.MetaRouterCandidateIDs])
	result := &basetypes.ExtractionResult{}
	Append(result, contracts)
	require.Empty(t, result.Edges)
}
func TestFindRouteHandlerNodeRequiresUniqueShortName(t *testing.T) {
	first := &basetypes.Node{ID: "first", Kind: basetypes.KindMethod, Name: "Get", TypeName: "First"}
	second := &basetypes.Node{ID: "second", Kind: basetypes.KindMethod, Name: "Get", TypeName: "Second"}
	require.Nil(t, findRouteHandlerNode([]*basetypes.Node{first, second}, "Get"))
	require.Equal(t, first, findRouteHandlerNode([]*basetypes.Node{first, second}, "First.Get"))
}
func TestMergeContracts_PrefersResolvedRouteHandler(t *testing.T) {
	contracts := mergeContracts([]contractmodel.Contract{
		{
			ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			FilePath: "routes.go", Line: 3, Origin: basetypes.OriginASTInferredFallback,
			Meta: map[string]any{basetypes.MetaRouteHandlers: []string{"GetUsers"}},
		},
		{
			ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "get-users", FilePath: "routes.go", Line: 3, Origin: basetypes.OriginASTResolved,
		},
	})
	require.Len(t, contracts, 1)
	require.Equal(t, "get-users", contracts[0].SymbolID)
	require.Equal(t, basetypes.OriginASTResolved, contracts[0].Origin)
}

func TestMergeContracts_PreservesPositiveLineFromLaterFact(t *testing.T) {
	contracts := mergeContracts([]contractmodel.Contract{
		{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider, FilePath: "routes.go"},
		{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider, FilePath: "routes.go", Line: 9},
	})
	require.Len(t, contracts, 1)
	require.Equal(t, 9, contracts[0].Line)
}
func TestMergeContracts_PrefersParserResolvedRouteOverFallbackCandidate(t *testing.T) {
	contracts := mergeContracts([]contractmodel.Contract{
		{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "fallback", FilePath: "routes.go", Line: 3,
			Meta: map[string]any{basetypes.MetaRouterResolutionState: basetypes.RouterResolutionCandidate}},
		{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "parser-handler", FilePath: "routes.go", Line: 3,
			Meta: map[string]any{basetypes.MetaRouterResolutionState: basetypes.RouterResolutionResolved}},
	})
	require.Len(t, contracts, 1)
	require.Equal(t, "parser-handler", contracts[0].SymbolID)
	require.Equal(t, basetypes.RouterResolutionResolved, contracts[0].Meta[basetypes.MetaRouterResolutionState])
}
func TestMergeContractsDoesNotLetUnknownFallbackOverrideResolvedParser(t *testing.T) {
	contracts := mergeContracts([]contractmodel.Contract{
		{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "parser-handler", FilePath: "routes.go", Line: 3,
			Meta: map[string]any{basetypes.MetaRouterResolutionState: basetypes.RouterResolutionResolved}},
		{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "fallback-handler", FilePath: "routes.go", Line: 3},
	})
	require.Len(t, contracts, 1)
	require.Equal(t, "parser-handler", contracts[0].SymbolID)
}
func TestMergeContracts_UnionsRouteHandlersAndClearsConflictingSymbol(t *testing.T) {
	contracts := mergeContracts([]contractmodel.Contract{
		{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "first", FilePath: "routes.go", Line: 3,
			Meta: map[string]any{basetypes.MetaRouteHandlers: []string{"first"}}},
		{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "second", FilePath: "routes.go", Line: 3,
			Meta: map[string]any{basetypes.MetaRouteHandlers: []string{"second"}}},
	})
	require.Len(t, contracts, 1)
	require.Empty(t, contracts[0].SymbolID)
	require.ElementsMatch(t, []string{"first", "second"}, contracts[0].Meta[basetypes.MetaRouteHandlers])
}
func TestExtractFile_UsesExplicitFallbackExtractors(t *testing.T) {
	src := []byte(`
package main
import "github.com/gin-gonic/gin"
func Register(r *gin.Engine) {
	r.GET("/api/users", getUsers)
}
func TestBuiltinExtractorsReturnsIndependentSlice(t *testing.T) {
	first := BuiltinExtractors()
	require.Len(t, first, 10)
	first[0] = nil
	second := BuiltinExtractors()
	require.Len(t, second, 10)
	require.NotNil(t, second[0])
}
func getUsers(c *gin.Context) {}
`)
	nodes := []*basetypes.Node{
		{ID: "register", Kind: basetypes.KindFunction, Name: "Register", FilePath: "app.go", StartLine: 3, EndLine: 5},
		{ID: "getUsers", Kind: basetypes.KindFunction, Name: "getUsers", FilePath: "app.go", StartLine: 7, EndLine: 7},
	}
	got := ExtractFile(context.Background(), Input{
		FilePath: "app.go",
		Source:   src,
		Language: basetypes.LanguageGo,
		Nodes:    nodes,
	}, nil)
	require.NotEmpty(t, got)
	require.Equal(t, "http::GET::/api/users", got[0].ID)
	require.Equal(t, "getUsers", got[0].SymbolID)
}
func TestExtractFile_AppliesParserContext(t *testing.T) {
	src := []byte(`
package main
import "github.com/gin-gonic/gin"
func Register(r *gin.Engine) {
	r.GET("/api/users", getUsers)
}
func getUsers(c *gin.Context) {}
`)
	nodes := []*basetypes.Node{
		{ID: "register", Kind: basetypes.KindFunction, Name: "Register", FilePath: "app.go", StartLine: 3, EndLine: 5},
		{ID: "getUsers", Kind: basetypes.KindFunction, Name: "getUsers", FilePath: "app.go", StartLine: 7, EndLine: 7},
	}
	parserContext := &basetypes.ParserContext{
		Workspace: &basetypes.WorkspaceContext{
			Root:        "/workspace",
			RepoPrefix:  "repo-a",
			WorkspaceID: "ws-1",
			ProjectID:   "project-a",
		},
		Module: &basetypes.ModuleContext{
			Root:       "/workspace/app",
			Language:   basetypes.LanguageGo,
			ModuleName: "example/app",
		},
	}
	got := ExtractFile(context.Background(), Input{
		FilePath: "app.go",
		Source:   src,
		Language: basetypes.LanguageGo,
		Nodes:    nodes,
		Context:  parserContext,
	}, nil)
	require.NotEmpty(t, got)
	require.Equal(t, "repo-a", got[0].RepoPrefix)
	require.Equal(t, "ws-1", got[0].WorkspaceID)
	require.Equal(t, "project-a", got[0].ProjectID)
	require.Empty(t, got[0].PkgName)
	require.Equal(t, "example/app", got[0].Meta[basetypes.MetaModuleName])
}
func TestExtractFile_ResolvesHTTPPathConstantBeforeFiltering(t *testing.T) {
	nodes := []*basetypes.Node{{
		ID: "routePath", Kind: basetypes.KindConstant, Name: "routePath", FilePath: "app.go",
		Meta: map[string]any{basetypes.MetaValue: "/api/users/{id}"},
	}}
	extractor := staticExtractor{contracts: []contractmodel.Contract{{
		ID: "http::GET::routePath", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		FilePath: "app.go", Meta: map[string]any{basetypes.MetaPath: "routePath", basetypes.MetaMethod: "GET"},
	}}}
	got := ExtractFile(context.Background(), Input{
		FilePath: "app.go",
		Source:   []byte("const routePath = \"/api/users/{id}\""),
		Language: basetypes.LanguageGo,
		Nodes:    nodes,
	}, []Extractor{extractor})
	require.Len(t, got, 1)
	require.Equal(t, "http::GET::/api/users/{p1}", got[0].ID)
	require.Equal(t, "/api/users/{p1}", got[0].Meta[basetypes.MetaPath])
	require.Equal(t, []string{"id"}, got[0].Meta[basetypes.MetaPathParams])
}
func TestExtractFile_FiltersNonHTTPProviderPath(t *testing.T) {
	extractor := staticExtractor{contracts: []contractmodel.Contract{{
		ID: "http::GET::/static/app.js", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		FilePath: "app.go", Meta: map[string]any{basetypes.MetaPath: "/static/app.js", basetypes.MetaMethod: "GET"},
	}}}
	got := ExtractFile(context.Background(), Input{FilePath: "app.go", Language: basetypes.LanguageGo}, []Extractor{extractor})
	require.Empty(t, got)
}
func TestExtractFile_KeepsHTTPConsumerURL(t *testing.T) {
	extractor := staticExtractor{contracts: []contractmodel.Contract{{
		ID: "http::GET::https://api.example.com/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		FilePath: "client.go", Meta: map[string]any{basetypes.MetaPath: "https://api.example.com/users", basetypes.MetaMethod: "GET"},
	}}}
	got := ExtractFile(context.Background(), Input{FilePath: "client.go", Language: basetypes.LanguageGo}, []Extractor{extractor})
	require.Len(t, got, 1)
	require.Equal(t, contractmodel.RoleConsumer, got[0].Role)
}
func TestExtractFile_ResolvesHTTPConsumerURLConstant(t *testing.T) {
	nodes := []*basetypes.Node{{
		ID: "apiURL", Kind: basetypes.KindConstant, Name: "apiURL", FilePath: "client.go",
		Meta: map[string]any{basetypes.MetaValue: "https://api.example.com/users"},
	}}
	extractor := staticExtractor{contracts: []contractmodel.Contract{{
		ID: "http::GET::apiURL", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		FilePath: "client.go", Meta: map[string]any{basetypes.MetaPath: "apiURL", basetypes.MetaMethod: "GET"},
	}}}
	got := ExtractFile(context.Background(), Input{FilePath: "client.go", Language: basetypes.LanguageGo, Nodes: nodes}, []Extractor{extractor})
	require.Len(t, got, 1)
	require.Equal(t, "/users", got[0].Meta[basetypes.MetaPath])
}

type staticExtractor struct {
	contracts []contractmodel.Contract
}

func (e staticExtractor) Extract(_ context.Context, _ string, _ []byte, _ memstore.ContextStore) []contractmodel.Contract {
	return e.contracts
}
func (e staticExtractor) SupportedLanguages() []string {
	return nil
}

// TestHTTPContractPreservesRegistrationColumn keeps same-line route projections distinguishable.
func TestHTTPContractPreservesRegistrationColumn(t *testing.T) {
	node := &basetypes.Node{ID: "route", Kind: basetypes.KindEvent, FilePath: "routes.go", StartLine: 3, StartCol: 29, Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaHTTPMethod: "GET", basetypes.MetaPath: "/items"}}
	contract := httpContract(node, "handler", node.FilePath)
	if contract == nil || contract.Column != 29 || contract.Line != 3 {
		t.Fatalf("contract location=%+v", contract)
	}
	projected := contractNode(*contract, contractSymbolBinding{})
	if projected.StartCol != 29 || basetypes.ToNodeFromID(projected.ID).StartCol != 29 {
		t.Fatalf("projected location=%+v", projected)
	}
}
