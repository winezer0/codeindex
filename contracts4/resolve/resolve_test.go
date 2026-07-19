package resolve

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/codeindex/contracts4/commit"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func TestBuildRegistry_UsesCanonicalContractIDAndScopedEdgeSymbol(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	commit.Append(result, []contracts3.Contract{{
		ID: "http::GET::/users", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Line: 3, Confidence: 0.9,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})
	result.Nodes[0].ID = "scoped-contract-node"
	result.Edges[0].From = "scoped-handler"
	result.Edges[0].To = "scoped-contract-node"
	store := memstore.NewMemoryStore(result.Nodes, result.Edges)

	reg := BuildRegistry(store, "")
	all := reg.All()

	require.Len(t, all, 1)
	require.Equal(t, "http::GET::/users", all[0].ID)
	require.Equal(t, "scoped-handler", all[0].SymbolID)
	require.Equal(t, contracts3.RoleProvider, all[0].Role)
}

func TestResolve_WritesProviderToConsumerEdge(t *testing.T) {
	nodes := []*basetypes.Node{
		contractNode("provider-contract", "http::GET::/users", contracts3.RoleProvider),
		contractNode("consumer-contract", "http::GET::/users", contracts3.RoleConsumer),
	}
	edges := []*basetypes.Edge{
		{From: "provider-symbol", To: "provider-contract", Kind: basetypes.EdgeProvides},
		{From: "consumer-symbol", To: "consumer-contract", Kind: basetypes.EdgeConsumes},
	}
	store := memstore.NewMemoryStore(nodes, edges)

	result := Resolve(store, Options{})

	require.Len(t, result.Matched, 1)
	require.NotNil(t, findEdge(store.AllEdges(), "provider-symbol", "consumer-symbol", basetypes.EdgeProvides))
}

func contractNode(id string, contractID string, role contracts3.Role) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: basetypes.KindContract, Name: contractID, FilePath: "app.go",
		Meta: map[string]any{
			basetypes.MetaContractID: contractID,
			basetypes.MetaType:       string(contracts3.ContractHTTP),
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
