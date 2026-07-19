package commit

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
)

func TestAppend_WritesContractNodeAndProvidesEdge(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contracts3.Contract{{
		ID: "http::GET::/users", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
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

func TestAppend_SkipsEdgeWhenSymbolMissing(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	Append(result, []contracts3.Contract{{
		ID: "env::DATABASE_URL", Type: contracts3.ContractEnv, Role: contracts3.RoleConsumer,
		FilePath: "app.go", Confidence: 0.8,
	}})

	require.Len(t, result.Nodes, 1)
	require.Empty(t, result.Edges)
}
