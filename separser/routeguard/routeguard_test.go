package routeguard

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

func TestIsHTTPPathKeepsCommonRoute(t *testing.T) {
	require.True(t, IsHTTPPath("/users"))
	require.True(t, IsHTTPPath("/api/users/{id}"))
}

func TestIsHTTPPathRejectsFilePath(t *testing.T) {
	require.False(t, IsHTTPPath("/static/app.js"))
	require.False(t, IsHTTPPath("./config.yml"))
}

func TestFilterHTTPPathsOnlyFiltersProviders(t *testing.T) {
	contracts := []contractmodel.Contract{
		{ID: "provider", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider, Meta: map[string]any{basetypes.MetaPath: "/static/app.js"}},
		{ID: "consumer", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer, Meta: map[string]any{basetypes.MetaPath: "https://api.example.com/users"}},
		{ID: "topic", Type: contractmodel.ContractTopic, Role: contractmodel.RoleProvider, Meta: map[string]any{basetypes.MetaPath: "/static/app.js"}},
	}

	got, removed := FilterHTTPPaths(contracts)

	require.Equal(t, 1, removed)
	require.Len(t, got, 2)
	require.Equal(t, "consumer", got[0].ID)
	require.Equal(t, "topic", got[1].ID)
}
