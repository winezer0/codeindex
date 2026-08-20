package synthesis

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

func TestAppend_WritesContractNodeAndRouteDispatchesEdge(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Language: basetypes.LanguageGo, Line: 7, Confidence: 0.9,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})

	require.Len(t, result.Nodes, 1)
	require.Len(t, result.Edges, 1)
	require.Equal(t, basetypes.KindContract, result.Nodes[0].Kind)
	require.Equal(t, basetypes.LanguageGo, result.Nodes[0].Language)
	require.Equal(t, "http::GET::/users", result.Nodes[0].Meta[basetypes.MetaContractID])
	require.NotNil(t, findEdge(result.Edges, "handler", "http::GET::/users", basetypes.EdgeProvides))
}

// TestAppendIsIdempotentForRepeatedProviderFacts keeps synthesized nodes and edges unique.
func TestAppendIsIdempotentForRepeatedProviderFacts(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	contract := contractmodel.Contract{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Language: basetypes.LanguageGo, Line: 7, Confidence: 0.9,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}
	Append(result, []contractmodel.Contract{contract})
	Append(result, []contractmodel.Contract{contract})

	require.Len(t, result.Nodes, 1)
	require.Len(t, result.Edges, 1)
	require.NotNil(t, findEdge(result.Edges, "handler", "http::GET::/users", basetypes.EdgeProvides))
}

func TestAppend_WritesUnresolvedRouteDispatch(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		FilePath: "routes.go", Line: 4, Confidence: 0.75,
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
		FilePath: "app.go", Confidence: 0.8,
	}})

	require.Len(t, result.Nodes, 1)
	require.Empty(t, result.Edges)
}

func TestAppend_WritesConsumerEdge(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		SymbolID: "client", FilePath: "client.go", Line: 11, Confidence: 0.8,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})

	require.Len(t, result.Nodes, 1)
	require.Len(t, result.Edges, 1)
	require.Equal(t, basetypes.EdgeConsumes, result.Edges[0].Kind)
	require.Equal(t, "client", result.Edges[0].From)
	require.Equal(t, "http::GET::/users", result.Edges[0].To)
	require.Equal(t, 0.8, result.Edges[0].Confidence)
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
