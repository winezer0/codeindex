package endpointresolve

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestResolvePathUsesConstantResolver(t *testing.T) {
	resolver := NewNodeResolver("app.go", []*basetypes.Node{{
		ID: "routePath", Kind: basetypes.KindConstant, Name: "routePath", FilePath: "app.go",
		Meta: map[string]any{basetypes.MetaValue: "/api/users"},
	}})

	got := ResolvePath("routePath", resolver)

	require.Equal(t, "/api/users", got)
}

func TestResolvePathUnwrapsQuotedLiteral(t *testing.T) {
	got := ResolvePath(`"/api/users"`, nil)

	require.Equal(t, "/api/users", got)
}

func TestExtractPathFromArgsReturnsFirstStringLiteral(t *testing.T) {
	got, ok := ExtractPathFromArgs(`publish("order.created", payload)`)

	require.True(t, ok)
	require.Equal(t, "order.created", got)
}

func TestNodeResolverIndexesWorkspaceIDBeforeRepoPrefix(t *testing.T) {
	resolver := NewNodeResolver("app.go", []*basetypes.Node{{
		ID:          "routePath",
		Kind:        basetypes.KindConstant,
		Name:        "routePath",
		FilePath:    "app.go",
		RepoPrefix:  "repo-a",
		WorkspaceID: "workspace-a",
		Meta:        map[string]any{basetypes.MetaValue: "/api/users"},
	}})

	require.Len(t, resolver.nodesByWorkspace["workspace-a"], 1)
	require.Empty(t, resolver.nodesByWorkspace["repo-a"])
}
