package synthesis

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// TestRouteRegistrationIdentity verifies distinct sites survive merge and graph publication.
func TestRouteRegistrationIdentity(t *testing.T) {
	base := contractmodel.Contract{ID: "http::GET::/same", Type: contractmodel.ContractHTTP,
		Role: contractmodel.RoleProvider, FilePath: "routes.js", Line: 3, Column: 1,
		SymbolID: "first", Language: basetypes.LanguageJavaScript,
		Meta: map[string]any{basetypes.MetaRouterScopeID: "router-a", basetypes.MetaFramework: basetypes.FrameworkExpress}}
	for _, test := range []struct {
		name   string
		change func(*contractmodel.Contract)
	}{
		{"line", func(c *contractmodel.Contract) { c.Line = 9 }},
		{"column", func(c *contractmodel.Contract) { c.Column = 20 }},
		{"scope", func(c *contractmodel.Contract) { c.Meta[basetypes.MetaRouterScopeID] = "router-b" }},
		{"framework", func(c *contractmodel.Contract) { c.Meta[basetypes.MetaFramework] = basetypes.FrameworkHono }},
	} {
		t.Run(test.name, func(t *testing.T) {
			other := base
			other.Meta = map[string]any{basetypes.MetaRouterScopeID: "router-a", basetypes.MetaFramework: basetypes.FrameworkExpress}
			other.SymbolID = "second"
			test.change(&other)
			got := mergeContracts([]contractmodel.Contract{base, other})
			require.Len(t, got, 2)
			require.Equal(t, []string{"first", "second"}, []string{got[0].SymbolID, got[1].SymbolID})
			first, second := contractNode(got[0], contractSymbolBinding{}), contractNode(got[1], contractSymbolBinding{})
			require.NotEqual(t, first.ID, second.ID)
			require.Equal(t, first.ID, contractSymbolEdges(got[0], "first")[0].To)
			require.Equal(t, second.ID, contractSymbolEdges(got[1], "second")[0].To)
		})
	}
}

// TestRouteFallbackIdentityAlignment verifies unknown fields are filled only for an unambiguous site.
func TestRouteFallbackIdentityAlignment(t *testing.T) {
	parser := contractmodel.Contract{ID: "http::GET::/same", Type: contractmodel.ContractHTTP,
		Role: contractmodel.RoleProvider, FilePath: "routes.js", Line: 3, Column: 1,
		SymbolID: "handler", Origin: basetypes.OriginASTResolved,
		Meta: map[string]any{basetypes.MetaRouterScopeID: "router-a", basetypes.MetaFramework: basetypes.FrameworkExpress}}
	fallback := parser
	fallback.Column, fallback.SymbolID, fallback.Meta, fallback.Origin = 0, "", nil, basetypes.OriginTextMatched
	got := mergeContracts([]contractmodel.Contract{fallback, parser})
	require.Len(t, got, 1)
	require.Equal(t, "handler", got[0].SymbolID)
	require.Equal(t, parser.Column, got[0].Column)
	require.Nil(t, fallback.Meta)
	other := parser
	other.Column, other.SymbolID = 20, "other"
	got = mergeContracts([]contractmodel.Contract{fallback, parser, other})
	require.Len(t, got, 3)
	require.Empty(t, got[0].SymbolID)
	// Alignment must not depend on input order.
	reverse := mergeContracts([]contractmodel.Contract{other, parser, fallback})
	require.True(t, reflect.DeepEqual(got[0], reverse[2]))
}

// TestRouteConflictCannotBeResolvedByRepeatingOneFact keeps equal evidence ambiguous.
func TestRouteConflictCannotBeResolvedByRepeatingOneFact(t *testing.T) {
	first := contractmodel.Contract{ID: "http::GET::/same", Type: contractmodel.ContractHTTP,
		Role: contractmodel.RoleProvider, FilePath: "routes.js", Line: 3, Column: 1,
		SymbolID: "first", Origin: basetypes.OriginASTResolved}
	second := first
	second.SymbolID = "second"
	for _, facts := range [][]contractmodel.Contract{{first, second, first}, {second, first, second}} {
		got := mergeContracts(facts)
		require.Len(t, got, 1)
		require.Empty(t, got[0].SymbolID)
	}
}
