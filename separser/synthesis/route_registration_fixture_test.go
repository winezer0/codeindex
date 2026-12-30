package synthesis

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	javascript "github.com/winezer0/parser/languages/javascript"
)

// TestRouteRegistrationSharedFixture exercises real parser facts through contract publication.
func TestRouteRegistrationSharedFixture(t *testing.T) {
	for _, test := range []struct {
		file string
		want map[string]string
	}{
		{"app.js", map[string]string{"first": basetypes.FrameworkExpress, "second": basetypes.FrameworkExpress}},
		{"mixed.js", map[string]string{"expressHandler": basetypes.FrameworkExpress, "fastifyHandler": basetypes.FrameworkFastify, "honoHandler": basetypes.FrameworkHono}},
	} {
		t.Run(test.file, func(t *testing.T) {
			path, err := testfixture.Path("others/route-registration/" + test.file)
			require.NoError(t, err)
			source, err := os.ReadFile(path)
			require.NoError(t, err)
			result, err := javascript.NewJavaScriptExtractor().Extract(test.file, source, nil)
			require.NoError(t, err)
			contracts := ExtractFile(t.Context(), Input{FilePath: test.file, Source: source, Language: basetypes.LanguageJavaScript, Nodes: result.Nodes, Edges: result.Edges}, nil)
			seen := map[string]string{}
			ids := map[string]bool{}
			for _, contract := range contracts {
				if contract.Role != contractmodel.RoleProvider || contract.Type != contractmodel.ContractHTTP {
					continue
				}
				handler := registrationHandlerName(result.Nodes, contract.SymbolID)
				framework, _ := contract.Meta[basetypes.MetaFramework].(string)
				require.NotEmpty(t, handler, "unbound or extra provider: %#v", contract)
				require.NotContains(t, seen, handler)
				seen[handler] = framework
				node := contractNode(contract, contractSymbolBinding{})
				require.False(t, ids[node.ID], "registration node collision")
				ids[node.ID] = true
				edges := contractSymbolEdges(contract, contract.SymbolID)
				require.NotEmpty(t, edges)
				require.Equal(t, node.ID, edges[0].To)
			}
			require.Equal(t, test.want, seen)
		})
	}
}

// registrationHandlerName resolves the provider endpoint from parser output.
func registrationHandlerName(nodes []*basetypes.Node, id string) string {
	for _, node := range nodes {
		if node.ID == id {
			return node.Name
		}
	}
	return ""
}
