package synthesis

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

func TestExtractFile_FromParserRouteEvent(t *testing.T) {
	symbol := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handler", FilePath: "app.go", StartLine: 1, EndLine: 10}
	event := &basetypes.Node{
		ID: "event-route", Kind: basetypes.KindEvent, Name: "GET /users",
		FilePath: "app.go", StartLine: 3,
		Meta: map[string]any{
			basetypes.MetaEventKind:  "route",
			basetypes.MetaPath:       "/users",
			basetypes.MetaHTTPMethod: "GET",
			basetypes.MetaFramework:  "gin",
		},
	}
	edge := &basetypes.Edge{From: "handler", To: "event-route", Kind: basetypes.EdgeEmits}

	got := ExtractFile(Input{
		FilePath: "app.go",
		Source: []byte(`
package main`),
		Language: "go",
		Nodes:    []*basetypes.Node{symbol, event},
		Edges:    []*basetypes.Edge{edge},
	}, nil)

	require.NotEmpty(t, got)
	require.Equal(t, model.ContractHTTP, got[0].Type)
	require.Equal(t, model.RoleProvider, got[0].Role)
	require.Equal(t, "handler", got[0].SymbolID)
	require.Equal(t, "http::GET::/users", got[0].ID)
}

func TestExtractFile_UsesExplicitFallbackExtractors(t *testing.T) {
	src := []byte(`
package main

func Register(r *gin.Engine) {
	r.GET("/api/users", getUsers)
}

func getUsers(c *gin.Context) {}
`)
	nodes := []*basetypes.Node{
		{ID: "register", Kind: basetypes.KindFunction, Name: "Register", FilePath: "app.go", StartLine: 3, EndLine: 5},
		{ID: "getUsers", Kind: basetypes.KindFunction, Name: "getUsers", FilePath: "app.go", StartLine: 7, EndLine: 7},
	}

	got := ExtractFile(Input{
		FilePath: "app.go",
		Source:   src,
		Language: "go",
		Nodes:    nodes,
	}, nil)

	require.NotEmpty(t, got)
	require.Equal(t, "http::GET::/api/users", got[0].ID)
	require.Equal(t, "getUsers", got[0].SymbolID)
}

func TestExtractFile_AppliesParserContext(t *testing.T) {
	src := []byte(`
package main

func Register(r *gin.Engine) {
	r.GET("/api/users", getUsers)
}

func getUsers(c *gin.Context) {}
`)
	nodes := []*basetypes.Node{
		{ID: "register", Kind: basetypes.KindFunction, Name: "Register", FilePath: "app.go", StartLine: 3, EndLine: 5},
		{ID: "getUsers", Kind: basetypes.KindFunction, Name: "getUsers", FilePath: "app.go", StartLine: 7, EndLine: 7},
	}
	context := &basetypes.ParserContext{
		Workspace: &basetypes.WorkspaceContext{
			Root:        "/workspace",
			RepoPrefix:  "repo-a",
			WorkspaceID: "ws-1",
			ProjectID:   "project-a",
		},
		Module: &basetypes.ModuleContext{
			Root:       "/workspace/app",
			Language:   "go",
			ModuleName: "example/app",
		},
	}

	got := ExtractFile(Input{
		FilePath: "app.go",
		Source:   src,
		Language: "go",
		Nodes:    nodes,
		Context:  context,
	}, nil)

	require.NotEmpty(t, got)
	require.Equal(t, "repo-a", got[0].RepoPrefix)
	require.Equal(t, "ws-1", got[0].WorkspaceID)
	require.Equal(t, "project-a", got[0].ProjectID)
	require.Equal(t, "example/app", got[0].PkgName)
	require.Equal(t, "example/app", got[0].Meta[basetypes.MetaModuleName])
}
