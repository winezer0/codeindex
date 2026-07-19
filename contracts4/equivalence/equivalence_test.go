package equivalence

import (
	"testing"

	"github.com/stretchr/testify/require"
	c3cfg "github.com/winezer0/codeindex/contracts3/cfgscan"
	c3code "github.com/winezer0/codeindex/contracts3/codescan"
	c3match "github.com/winezer0/codeindex/contracts3/matching"
	c4cfg "github.com/winezer0/codeindex/contracts4/cfgscan"
	c4code "github.com/winezer0/codeindex/contracts4/codescan"
	c4match "github.com/winezer0/codeindex/contracts4/matching"
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func TestContracts3And4CodescanEquivalent(t *testing.T) {
	src := []byte(`package main
import "github.com/gin-gonic/gin"
func setup(r *gin.Engine) {
	r.GET("/users/:id", getUser)
}
func getUser(c *gin.Context) {}
`)
	nodes := []*basetypes.Node{
		{ID: "setup", Kind: basetypes.KindFunction, Name: "setup", FilePath: "routes.go", StartLine: 3, EndLine: 5},
		{ID: "getUser", Kind: basetypes.KindFunction, Name: "getUser", FilePath: "routes.go", StartLine: 6, EndLine: 6},
	}
	store := memstore.NewMemoryStore(nodes, nil)

	oldContracts := (&c3code.HTTPExtractor{}).Extract("routes.go", src, store)
	newContracts := (&c4code.HTTPExtractor{}).Extract("routes.go", src, store)

	require.Equal(t, oldContracts, newContracts)
}

func TestContracts3And4CfgscanEquivalent(t *testing.T) {
	tests := []struct {
		name string
		old  interface {
			Extract(string, []byte, memstore.Store) []model.Contract
		}
		new interface {
			Extract(string, []byte, memstore.Store) []model.Contract
		}
		filePath string
		source   string
	}{
		{
			name:     "OpenAPI JSON",
			old:      &c3cfg.OpenAPIExtractor{},
			new:      &c4cfg.OpenAPIExtractor{},
			filePath: "openapi.json",
			source:   `{"openapi":"3.0.0","paths":{"/users":{"get":{"operationId":"listUsers"}}}}`,
		},
		{
			name:     "go.mod",
			old:      &c3cfg.GoModExtractor{},
			new:      &c4cfg.GoModExtractor{},
			filePath: "go.mod",
			source: `module example/app

require github.com/stretchr/testify v1.10.0`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldContracts := tt.old.Extract(tt.filePath, []byte(tt.source), memstore.New())
			newContracts := tt.new.Extract(tt.filePath, []byte(tt.source), memstore.New())

			require.Equal(t, oldContracts, newContracts)
		})
	}
}

func TestContracts3And4MatchingEquivalent(t *testing.T) {
	reg := model.NewRegistry()
	reg.Add(model.Contract{
		ID: "http::GET::/users", Type: model.ContractHTTP, Role: model.RoleProvider,
		SymbolID: "handler", WorkspaceID: "ws-1",
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	})
	reg.Add(model.Contract{
		ID: "http::GET::/users", Type: model.ContractHTTP, Role: model.RoleConsumer,
		SymbolID: "client", WorkspaceID: "ws-1",
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"},
	})

	oldResult := c3match.Match(reg)
	newResult := c4match.Match(reg)

	require.Len(t, newResult.Matched, len(oldResult.Matched))
	require.Len(t, newResult.OrphanProviders, len(oldResult.OrphanProviders))
	require.Len(t, newResult.OrphanConsumers, len(oldResult.OrphanConsumers))
	require.Equal(t, oldResult.Matched[0].ContractID, newResult.Matched[0].ContractID)
	require.Equal(t, oldResult.Matched[0].Provider, newResult.Matched[0].Provider)
	require.Equal(t, oldResult.Matched[0].Consumer, newResult.Matched[0].Consumer)
	require.Equal(t, oldResult.Matched[0].CrossRepo, newResult.Matched[0].CrossRepo)
	require.Equal(t, oldResult.Matched[0].CrossProject, newResult.Matched[0].CrossProject)
	require.Equal(t, oldResult.Matched[0].IntraProject, newResult.Matched[0].IntraProject)
}
