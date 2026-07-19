package commit

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
)

func TestAppend_WritesContractNodeAndProvidesEdge(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []model.Contract{{
		ID: "http::GET::/users", Type: model.ContractHTTP, Role: model.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Line: 7, Confidence: 0.9,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})

	require.Len(t, result.Nodes, 1)
	require.Len(t, result.Edges, 1)
	require.Equal(t, basetypes.KindContract, result.Nodes[0].Kind)
	require.Equal(t, "http::GET::/users", result.Nodes[0].Meta[basetypes.MetaContractID])
	require.Equal(t, basetypes.EdgeProvides, result.Edges[0].Kind)
	require.Equal(t, "handler", result.Edges[0].From)
	require.Equal(t, "http::GET::/users", result.Edges[0].To)
}

func TestAppend_WritesContractScopeFields(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []model.Contract{{
		ID: "http::GET::/users", Type: model.ContractHTTP, Role: model.RoleProvider,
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
	Append(result, []model.Contract{{
		ID: "env::DATABASE_URL", Type: model.ContractEnv, Role: model.RoleConsumer,
		FilePath: "app.go", Confidence: 0.8,
	}})

	require.Len(t, result.Nodes, 1)
	require.Empty(t, result.Edges)
}

func TestAppend_WritesConsumerEdge(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []model.Contract{{
		ID: "http::GET::/users", Type: model.ContractHTTP, Role: model.RoleConsumer,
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

func TestAppend_SkipsNilResultAndEmptyID(t *testing.T) {
	Append(nil, []model.Contract{{
		ID: "http::GET::/users", Type: model.ContractHTTP, Role: model.RoleProvider,
	}})

	result := &basetypes.ExtractionResult{}
	Append(result, []model.Contract{{
		Type: model.ContractHTTP, Role: model.RoleProvider, SymbolID: "handler",
	}})

	require.Empty(t, result.Nodes)
	require.Empty(t, result.Edges)
}
