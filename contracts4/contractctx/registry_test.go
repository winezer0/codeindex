package contractctx

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/contracts4/commit"
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func TestBuildRegistryUsesCanonicalContractIDAndScopedEdgeSymbol(t *testing.T) {
	result := &basetypes.ExtractionResult{}
	commit.Append(result, []model.Contract{{
		ID: "http::GET::/users", Type: model.ContractHTTP, Role: model.RoleProvider,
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
	require.Equal(t, model.RoleProvider, all[0].Role)
}

func TestBuildRegistryPreservesScopeAndContextMeta(t *testing.T) {
	node := contractNode("provider-contract", "http::GET::/users", model.RoleProvider)
	node.RepoPrefix = "repo-a"
	node.WorkspaceID = "ws-1"
	node.ProjectID = "project-a"
	node.PkgName = "example/app"
	node.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaModuleName] = "example/app"
	node.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaWorkspaceID] = "ws-1"
	store := memstore.NewMemoryStore([]*basetypes.Node{node}, []*basetypes.Edge{
		{From: "provider-symbol", To: "provider-contract", Kind: basetypes.EdgeProvides},
	})

	reg := BuildRegistry(store, "repo-a")
	got, ok := reg.ByID("http::GET::/users")

	require.True(t, ok)
	require.Equal(t, "repo-a", got.RepoPrefix)
	require.Equal(t, "ws-1", got.WorkspaceID)
	require.Equal(t, "project-a", got.ProjectID)
	require.Equal(t, "example/app", got.PkgName)
	require.Equal(t, "example/app", got.Meta[basetypes.MetaModuleName])
	require.Equal(t, "ws-1", got.Meta[basetypes.MetaWorkspaceID])
}

func contractNode(id string, contractID string, role model.Role) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: basetypes.KindContract, Name: contractID, FilePath: "app.go",
		Meta: map[string]any{
			basetypes.MetaContractID: contractID,
			basetypes.MetaType:       string(model.ContractHTTP),
			basetypes.MetaRole:       string(role),
			basetypes.MetaContractMeta: map[string]any{
				basetypes.MetaPath:   "/users",
				basetypes.MetaMethod: "GET",
			},
		},
	}
}
