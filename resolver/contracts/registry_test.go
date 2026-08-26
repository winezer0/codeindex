package contracts

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/codeindex/separser/synthesis"
	"github.com/winezer0/parser/basetypes"
)

func TestBuildRegistryUsesCanonicalContractIDAndScopedEdgeSymbol(t *testing.T) {
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{ID: "handler", Kind: basetypes.KindFunction}}}
	synthesis.Append(result, []contractmodel.Contract{{
		ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: "handler", FilePath: "app.go", Line: 3, Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	}})
	var contractNode *basetypes.Node
	for _, node := range result.Nodes {
		if node.Kind == basetypes.KindContract {
			contractNode = node
		}
	}
	contractNode.ID = "scoped-contract-node"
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

func TestBuildRegistryPreservesScopeAndContextMeta(t *testing.T) {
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

func TestBuildRegistryUsesBatchIncomingEdgesWhenAvailable(t *testing.T) {
	provider := contractNode("provider-contract", "http::GET::/users", contractmodel.RoleProvider)
	consumer := contractNode("consumer-contract", "http::GET::/users", contractmodel.RoleConsumer)
	base := graph_memory.New()
	base.AddBatchContext(context.Background(), []*basetypes.Node{provider, consumer}, []*basetypes.Edge{
		{From: "provider-handler", To: provider.ID, Kind: basetypes.EdgeProvides},
		{From: "consumer-handler", To: consumer.ID, Kind: basetypes.EdgeConsumes},
	})
	store := &batchTrackingStore{Store: base, Base: base}

	reg, err := BuildRegistry(context.Background(), store, "")
	require.NoError(t, err)
	contracts := reg.All()

	require.Equal(t, 1, store.batchCalls)
	require.Len(t, store.batchIDs, 2)
	providerContract, ok := contractByRole(contracts, contractmodel.RoleProvider)
	require.True(t, ok)
	require.Equal(t, "provider-handler", providerContract.SymbolID)
	consumerContract, ok := contractByRole(contracts, contractmodel.RoleConsumer)
	require.True(t, ok)
	require.Equal(t, "consumer-handler", consumerContract.SymbolID)
}

func contractByID(contracts []contractmodel.Contract, id string) (contractmodel.Contract, bool) {
	for _, contract := range contracts {
		if contract.ID == id {
			return contract, true
		}
	}
	return contractmodel.Contract{}, false
}

func contractByRole(contracts []contractmodel.Contract, role contractmodel.Role) (contractmodel.Contract, bool) {
	for _, contract := range contracts {
		if contract.Role == role {
			return contract, true
		}
	}
	return contractmodel.Contract{}, false
}

func newContractTestStore(nodes []*basetypes.Node, edges []*basetypes.Edge) graph_store.Store {
	store := graph_memory.New()
	if err := store.AddBatchContext(context.Background(), nodes, edges); err != nil {
		panic(err)
	}
	return store
}

type batchTrackingStore struct {
	graph_store.Store
	Base       graph_store.Store
	batchCalls int
	batchIDs   []string
}

func (s *batchTrackingStore) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	s.batchCalls++
	s.batchIDs = append([]string(nil), ids...)
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		out[id], _ = s.Base.GetInEdgesContext(ctx, id)
	}
	return out, nil
}
