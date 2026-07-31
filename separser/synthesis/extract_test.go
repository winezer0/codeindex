package synthesis

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func TestExtractFile_FromParserRouteEvent(t *testing.T) {
	symbol := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handler", FilePath: "app.go", StartLine: 1, EndLine: 10}
	event := &basetypes.Node{
		ID: "event-route", Kind: basetypes.KindEvent, Name: "GET /users",
		FilePath: "app.go", StartLine: 3,
		Meta: map[string]any{
			basetypes.MetaEventKind:  basetypes.EventKindRoute,
			basetypes.MetaPath:       "/users",
			basetypes.MetaHTTPMethod: "GET",
			basetypes.MetaFramework:  basetypes.FrameworkGin,
		},
	}
	edge := &basetypes.Edge{From: "handler", To: "event-route", Kind: basetypes.EdgeEmits}

	got := ExtractFile(Input{
		FilePath: "app.go",
		Source: []byte(`
package main`),
		Language: basetypes.LanguageGo,
		Nodes:    []*basetypes.Node{symbol, event},
		Edges:    []*basetypes.Edge{edge},
	}, nil)

	require.NotEmpty(t, got)
	require.Equal(t, contractmodel.ContractHTTP, got[0].Type)
	require.Equal(t, contractmodel.RoleProvider, got[0].Role)
	require.Equal(t, "handler", got[0].SymbolID)
	require.Equal(t, "http::GET::/users", got[0].ID)
}

func TestExtractFile_UsesExplicitFallbackExtractors(t *testing.T) {
	src := []byte(`
package main

func Register(r *gin.Engine) {
	r.GET("/api/users", getUsers)
}

func TestBuiltinExtractorsReturnsIndependentSlice(t *testing.T) {
	first := BuiltinExtractors()
	require.Len(t, first, 10)
	first[0] = nil

	second := BuiltinExtractors()
	require.Len(t, second, 10)
	require.NotNil(t, second[0])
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
		Language: basetypes.LanguageGo,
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
			Language:   basetypes.LanguageGo,
			ModuleName: "example/app",
		},
	}

	got := ExtractFile(Input{
		FilePath: "app.go",
		Source:   src,
		Language: basetypes.LanguageGo,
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

func TestExtractFile_ResolvesHTTPPathConstantBeforeFiltering(t *testing.T) {
	nodes := []*basetypes.Node{{
		ID: "routePath", Kind: basetypes.KindConstant, Name: "routePath", FilePath: "app.go",
		Meta: map[string]any{basetypes.MetaValue: "/api/users/{id}"},
	}}
	extractor := staticExtractor{contracts: []contractmodel.Contract{{
		ID: "http::GET::routePath", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		FilePath: "app.go", Meta: map[string]any{basetypes.MetaPath: "routePath", basetypes.MetaMethod: "GET"},
	}}}

	got := ExtractFile(Input{
		FilePath: "app.go",
		Source:   []byte("const routePath = \"/api/users/{id}\""),
		Language: basetypes.LanguageGo,
		Nodes:    nodes,
	}, []Extractor{extractor})

	require.Len(t, got, 1)
	require.Equal(t, "http::GET::/api/users/{p1}", got[0].ID)
	require.Equal(t, "/api/users/{p1}", got[0].Meta[basetypes.MetaPath])
	require.Equal(t, []string{"id"}, got[0].Meta[basetypes.MetaPathParams])
}

func TestExtractFile_FiltersNonHTTPProviderPath(t *testing.T) {
	extractor := staticExtractor{contracts: []contractmodel.Contract{{
		ID: "http::GET::/static/app.js", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		FilePath: "app.go", Meta: map[string]any{basetypes.MetaPath: "/static/app.js", basetypes.MetaMethod: "GET"},
	}}}

	got := ExtractFile(Input{FilePath: "app.go", Language: basetypes.LanguageGo}, []Extractor{extractor})

	require.Empty(t, got)
}

func TestExtractFile_KeepsHTTPConsumerURL(t *testing.T) {
	extractor := staticExtractor{contracts: []contractmodel.Contract{{
		ID: "http::GET::https://api.example.com/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		FilePath: "client.go", Meta: map[string]any{basetypes.MetaPath: "https://api.example.com/users", basetypes.MetaMethod: "GET"},
	}}}

	got := ExtractFile(Input{FilePath: "client.go", Language: basetypes.LanguageGo}, []Extractor{extractor})

	require.Len(t, got, 1)
	require.Equal(t, contractmodel.RoleConsumer, got[0].Role)
}

func TestExtractFile_ResolvesHTTPConsumerURLConstant(t *testing.T) {
	nodes := []*basetypes.Node{{
		ID: "apiURL", Kind: basetypes.KindConstant, Name: "apiURL", FilePath: "client.go",
		Meta: map[string]any{basetypes.MetaValue: "https://api.example.com/users"},
	}}
	extractor := staticExtractor{contracts: []contractmodel.Contract{{
		ID: "http::GET::apiURL", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
		FilePath: "client.go", Meta: map[string]any{basetypes.MetaPath: "apiURL", basetypes.MetaMethod: "GET"},
	}}}

	got := ExtractFile(Input{FilePath: "client.go", Language: basetypes.LanguageGo, Nodes: nodes}, []Extractor{extractor})

	require.Len(t, got, 1)
	require.Equal(t, "/users", got[0].Meta[basetypes.MetaPath])
}

type staticExtractor struct {
	contracts []contractmodel.Contract
}

func (e staticExtractor) Extract(_ string, _ []byte, _ memstore.Store) []contractmodel.Contract {
	return e.contracts
}

func (e staticExtractor) SupportedLanguages() []string {
	return nil
}
