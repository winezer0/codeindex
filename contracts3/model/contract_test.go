package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMakeHTTPContractID_NormalizesPath(t *testing.T) {
	id, path, params := MakeHTTPContractID("GET", "/users/:id")

	require.Equal(t, "http::GET::/users/{p1}", id)
	require.Equal(t, "/users/{p1}", path)
	require.Equal(t, []string{"id"}, params)
}

func TestRegistryIndexesContracts(t *testing.T) {
	reg := NewRegistry()
	c := Contract{
		ID:          "http::GET::/users",
		Type:        ContractHTTP,
		Role:        RoleProvider,
		SymbolID:    "handler",
		FilePath:    "app.go",
		RepoPrefix:  "repo",
		WorkspaceID: "workspace",
	}

	reg.Add(c)

	require.Equal(t, 1, reg.Count())
	got, ok := reg.ByID(c.ID)
	require.True(t, ok)
	require.Equal(t, c.ID, got.ID)
	require.Len(t, reg.ByFile("app.go"), 1)
	require.Len(t, reg.BySymbol("handler"), 1)
	require.Len(t, reg.ByRepo("repo"), 1)
	require.Len(t, reg.ByWorkspace("workspace"), 1)
	require.Len(t, reg.ByTypeAndRole(ContractHTTP, RoleProvider, "workspace"), 1)
}

func TestRegistryEvictRepo(t *testing.T) {
	reg := NewRegistry()
	reg.Add(Contract{ID: "a", Type: ContractHTTP, Role: RoleProvider, RepoPrefix: "repo"})
	reg.Add(Contract{ID: "b", Type: ContractHTTP, Role: RoleConsumer, RepoPrefix: "other"})

	removed := reg.EvictRepo("repo")

	require.Equal(t, 1, removed)
	require.Equal(t, 1, reg.Count())
	_, ok := reg.ByID("a")
	require.False(t, ok)
}
