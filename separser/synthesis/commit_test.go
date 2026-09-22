package synthesis

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

func TestAppend_WritesContractNodeAndRouteToHandlerEdge(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{ID: "handler", Kind: basetypes.KindFunction}}}
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Language: basetypes.LanguageGo, Line: 7, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})
	require.Len(t, result.Nodes, 2)
	require.Len(t, result.Edges, 1)
	contract := findContractNode(result.Nodes)
	require.NotNil(t, contract)
	require.Equal(t, basetypes.LanguageGo, contract.Language)
	require.Equal(t, "http::GET::/users", contract.QualName)
	require.Equal(t, 7, contract.StartLine)
	require.Equal(t, 7, contract.EndLine)
	require.Equal(t, "handler", contract.Meta[basetypes.MetaSymbolID])
	require.Equal(t, "http::GET::/users", contract.Meta[basetypes.MetaContractID])
	provides := findEdge(result.Edges, "handler", contract.ID, basetypes.EdgeProvides)
	require.NotNil(t, provides)
	binding, ok := basetypes.FrameworkBindingFromMeta(provides.Meta)
	require.True(t, ok)
	require.True(t, binding.Valid())
	require.Equal(t, basetypes.FrameworkBindingRoute, binding.Kind)
	require.NotEmpty(t, binding.RegistrationID)
	require.NotEmpty(t, binding.DispatchID)
	require.Equal(t, contract.ID, binding.SourceContractID)
	require.Equal(t, "handler", binding.TargetCallableID)
}

// TestAppend_WritesGRPCAsContractNode verifies that gRPC protocol identity is
// represented by contract_type rather than a dedicated node kind.
func TestAppend_WritesGRPCAsContractNode(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{ID: "handler", Kind: basetypes.KindMethod}}}
	Append(result, []contractmodel.Contract{{
		ID: "grpc::UserService::GetUser", Type: contractmodel.ContractGRPC, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "user.proto", Language: "protobuf", Line: 12,
		Origin: basetypes.OriginTextMatched,
		Meta:   map[string]any{basetypes.MetaService: "UserService", basetypes.MetaMethod: "GetUser"},
	}})

	contract := findContractNode(result.Nodes)
	require.NotNil(t, contract)
	require.Equal(t, basetypes.KindContract, contract.Kind)
	require.Equal(t, basetypes.ContractGRPC, contract.Meta[basetypes.MetaContractType])
	require.Equal(t, "grpc::UserService::GetUser", contract.Meta[basetypes.MetaContractID])
	_, hasLegacyType := contract.Meta[basetypes.MetaType]
	require.False(t, hasLegacyType)
	require.NotNil(t, findEdge(result.Edges, "handler", contract.ID, basetypes.EdgeProvides))
}

// TestAppendIsIdempotentForRepeatedProviderFacts keeps synthesized nodes and edges unique.
func TestAppendIsIdempotentForRepeatedProviderFacts(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{ID: "handler", Kind: basetypes.KindFunction}}}
	contract := contractmodel.Contract{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Language: basetypes.LanguageGo, Line: 7, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}
	Append(result, []contractmodel.Contract{contract})
	Append(result, []contractmodel.Contract{contract})
	require.Len(t, result.Nodes, 2)
	require.Len(t, result.Edges, 1)
	require.NotNil(t, findEdge(result.Edges, "handler", findContractNode(result.Nodes).ID, basetypes.EdgeProvides))
}

// TestAppendKeepsProviderAndConsumerContractInstancesSeparate verifies that one canonical contract ID can have distinct graph nodes.
func TestAppendKeepsProviderAndConsumerContractInstancesSeparate(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{
		{ID: "handler", Kind: basetypes.KindFunction},
		{ID: "client", Kind: basetypes.KindFunction},
	}}
	contracts := []contractmodel.Contract{
		{ID: "http::GET::/api", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "handler", FilePath: "main.go", Language: basetypes.LanguageGo, Line: 10, Origin: basetypes.OriginTextMatched},
		{ID: "http::GET::/api", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
			SymbolID: "client", FilePath: "main.go", Language: basetypes.LanguageGo, Line: 20, Origin: basetypes.OriginTextMatched},
	}
	Append(result, contracts)
	require.Len(t, result.Nodes, 4)
	require.Len(t, result.Edges, 2)
	roles := make(map[string]*basetypes.Node, len(result.Nodes))
	for _, node := range result.Nodes {
		if node.Kind != basetypes.KindContract {
			continue
		}
		roles[node.Meta[basetypes.MetaRole].(string)] = node
		require.Equal(t, "http::GET::/api", node.Meta[basetypes.MetaContractID])
	}
	provider := roles[string(contractmodel.RoleProvider)]
	consumer := roles[string(contractmodel.RoleConsumer)]
	require.NotNil(t, provider)
	require.NotNil(t, consumer)
	require.NotEqual(t, provider.ID, consumer.ID)
	require.NotNil(t, findEdge(result.Edges, "handler", provider.ID, basetypes.EdgeProvides))
	require.NotNil(t, findEdge(result.Edges, "client", consumer.ID, basetypes.EdgeConsumes))
}

// TestAppendPreservesParserRouteProvides keeps parser-owned route facts authoritative.
func TestAppendPreservesParserRouteProvides(t *testing.T) {
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{
			{ID: "handler", Kind: basetypes.KindFunction, Name: "handler", FilePath: "routes.go"},
			{ID: "route-event", Kind: basetypes.KindEvent, FilePath: "routes.go", Meta: map[string]any{
				basetypes.MetaEventKind:     basetypes.EventKindRoute,
				basetypes.MetaRouteHandlers: []string{"handler"},
			}},
		},
		Edges: []*basetypes.Edge{{From: "handler", To: "route-event", Kind: basetypes.EdgeProvides}},
	}
	contract := contractmodel.Contract{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "routes.go", Language: basetypes.LanguageGo, Line: 3, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}
	Append(result, []contractmodel.Contract{contract})
	Append(result, []contractmodel.Contract{contract})
	parserProvides := 0
	for _, edge := range result.Edges {
		if edge != nil && edge.From == "handler" && edge.To == "route-event" && edge.Kind == basetypes.EdgeProvides {
			parserProvides++
		}
	}
	require.Equal(t, 1, parserProvides)
	require.Len(t, result.Edges, 2)
}
func TestAppendDeduplicatesProviderFactsWithDifferentMetadata(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{ID: "handler", Kind: basetypes.KindFunction}}}
	result.AddEdge(&basetypes.Edge{
		From: "handler", To: "http::GET::/users", Kind: basetypes.EdgeProvides,
		SourceFile: "routes.go", Line: 3, Meta: map[string]any{"source": "parser"},
	})
	result.AddEdge(&basetypes.Edge{
		From: "handler", To: "http::GET::/users", Kind: basetypes.EdgeProvides,
		SourceFile: "contract.go", Line: 9, Meta: map[string]any{"source": "synthesis"},
	})
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "contract.go", Language: basetypes.LanguageGo, Line: 9, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})
	count := 0
	for _, edge := range result.Edges {
		if edge != nil && edge.From == "handler" && edge.To == "http::GET::/users" && edge.Kind == basetypes.EdgeProvides {
			count++
		}
	}
	require.Equal(t, 1, count)
}
func TestAppend_WritesUnresolvedRouteDispatch(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		FilePath: "routes.go", Line: 4, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{
			basetypes.MetaPath:          "/users",
			basetypes.MetaMethod:        "GET",
			basetypes.MetaRouteHandlers: []string{"external.GetUsers"},
		},
	}})
	require.Empty(t, result.Edges)
	require.Equal(t, []string{"external.GetUsers"}, result.Nodes[0].Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaRouteHandlers])
}
func TestAppend_WritesContractScopeFields(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		FilePath: "app.go", RepoPrefix: "repo-a", WorkspaceID: "ws-1", ProjectID: "project-a", PkgName: "example/app",
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})
	require.Len(t, result.Nodes, 1)
	require.Equal(t, "repo-a", result.Nodes[0].RepoPrefix)
	require.Equal(t, "ws-1", result.Nodes[0].WorkspaceID)
	require.Equal(t, "project-a", result.Nodes[0].ProjectID)
	require.Equal(t, "example/app", result.Nodes[0].PkgName)
}
func TestAppend_SkipsEdgeWhenSymbolMissing(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contractmodel.Contract{{
		ID: "env::DATABASE_URL", Type: contractmodel.ContractEnv, Role: contractmodel.RoleConsumer,
		FilePath: "app.go", Origin: basetypes.OriginTextMatched,
	}})
	require.Len(t, result.Nodes, 1)
	require.Empty(t, result.Edges)
}
func TestAppend_WritesConsumerEdge(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{ID: "client", Kind: basetypes.KindFunction}}}
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "client", FilePath: "client.go", Line: 11, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})
	require.Len(t, result.Nodes, 2)
	require.Len(t, result.Edges, 1)
	require.Equal(t, basetypes.EdgeConsumes, result.Edges[0].Kind)
	require.Equal(t, "client", result.Edges[0].From)
	require.Equal(t, findContractNode(result.Nodes).ID, result.Edges[0].To)
	require.Equal(t, basetypes.OriginTextMatched, result.Edges[0].Origin)
}

func TestAppendPromotesHTTPMetadataToContractNode(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contractmodel.Contract{{
		ID: "external::GET::www.baidu.com::/", Type: contractmodel.ContractHTTP,
		Role: contractmodel.RoleConsumer, SymbolID: "client", FilePath: "client.go",
		Meta: map[string]any{
			basetypes.MetaHTTPHost:     "www.baidu.com",
			basetypes.MetaPath:         "/",
			basetypes.MetaHTTPExternal: true,
		},
	}})
	node := findContractNode(result.Nodes)
	require.NotNil(t, node)
	require.Equal(t, "www.baidu.com", node.Meta[basetypes.MetaHTTPHost])
	require.Equal(t, "/", node.Meta[basetypes.MetaPath])
	require.Equal(t, true, node.Meta[basetypes.MetaHTTPExternal])
}

func TestAppendSeparatesContractQualNameFromSymbolID(t *testing.T) {
	owner := &basetypes.Node{Kind: basetypes.KindConstant, Name: "query", QualName: "api.query", FilePath: "client.go"}
	owner.InitNodeID()
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{owner}}
	Append(result, []contractmodel.Contract{{
		ID: "graphql::user", Type: contractmodel.ContractGraphQL, Role: contractmodel.RoleConsumer,
		SymbolID: "api.query", FilePath: "client.go", Line: 2,
	}})
	require.Len(t, result.Edges, 1)
	require.Equal(t, owner.ID, result.Edges[0].From)
	contract := findContractNode(result.Nodes)
	require.NotNil(t, contract)
	require.Equal(t, "graphql::user", contract.QualName)
	require.Equal(t, "api.query", contract.Meta[basetypes.MetaSymbolID])
}
func TestAppendRetainsEvidenceWhenContractSourceIsAmbiguous(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{
		{ID: "handler-a", Kind: basetypes.KindFunction, QualName: "api.handler"},
		{ID: "handler-b", Kind: basetypes.KindFunction, QualName: "api.handler"},
	}}
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "api.handler", FilePath: "routes.go", Language: basetypes.LanguageGo,
	}})
	require.Empty(t, result.Edges)
	node := findContractNode(result.Nodes)
	require.Equal(t, "ambiguous", node.Meta[basetypes.MetaContractBindingStatus])
	require.Equal(t, "multiple_qualified_sources", node.Meta[basetypes.MetaContractBindingReason])
	require.ElementsMatch(t, []string{"handler-a", "handler-b"}, node.Meta[basetypes.MetaContractBindingCandidates])
}
func findEdge(edges []*basetypes.Edge, from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, edge := range edges {
		if edge != nil && edge.From == from && edge.To == to && edge.Kind == kind {
			return edge
		}
	}
	return nil
}
func findEdgeByKind(edges []*basetypes.Edge, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, edge := range edges {
		if edge != nil && edge.Kind == kind {
			return edge
		}
	}
	return nil
}
func findContractNode(nodes []*basetypes.Node) *basetypes.Node {
	for _, node := range nodes {
		if node != nil && node.Kind == basetypes.KindContract {
			return node
		}
	}
	return nil
}
func TestAppend_SkipsNilResultAndEmptyID(t *testing.T) {
	Append(nil, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
	}})
	result := &basetypes.ExtractionResult{}
	Append(result, []contractmodel.Contract{{
		Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider, SymbolID: "handler",
	}})
	require.Empty(t, result.Nodes)
	require.Empty(t, result.Edges)
}
