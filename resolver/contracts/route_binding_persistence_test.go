package contracts

import (
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// TestHandlerBindingPreservesExistingOccurrence retains unknown columns, scope metadata and registration identity.
func TestHandlerBindingPreservesExistingOccurrence(t *testing.T) {
	for _, bound := range []bool{false, true} {
		t.Run(map[bool]string{false: "upgrade", true: "bound"}[bound], func(t *testing.T) {
			handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handler", FilePath: "routes.js"}
			contract := contractNode("route", "http::GET::/api/items", contractmodel.RoleProvider)
			contract.FilePath, contract.StartLine, contract.StartCol = "routes.js", 6, 1
			edge := &basetypes.Edge{From: handler.ID, To: contract.ID, Kind: basetypes.EdgeProvides, SourceFile: "routes.js", Line: 6,
				Meta: map[string]any{basetypes.MetaContractID: "http::GET::/items", basetypes.MetaScopeID: "scope-original"}}
			if bound {
				edge.Meta = basetypes.ApplyFrameworkBinding(edge.Meta, basetypes.NewAuthoritativeRouteBinding("routes.js", 6, "http::GET::/items", contract.ID, handler.ID))
			}
			store := newContractTestStore([]*basetypes.Node{handler, contract}, []*basetypes.Edge{edge})
			for range 2 {
				require.NoError(t, addHandlerProvideEdge(t.Context(), store, handler, contract))
			}
			edges := graph_testutil.AllEdges(t, t.Context(), store)
			require.Len(t, edges, 1)
			require.Equal(t, 0, edges[0].SourceCol)
			require.Equal(t, "scope-original", edges[0].Meta[basetypes.MetaScopeID])
			binding, ok := basetypes.FrameworkBindingFromMeta(edges[0].Meta)
			require.True(t, ok)
			require.True(t, binding.HasRouteIdentity())
			require.Equal(t, contract.ID, binding.SourceContractID)
			if bound {
				require.Equal(t, "routes.js:6:http::GET::/items", binding.RegistrationID)
				require.Equal(t, "http::GET::/items", edges[0].Meta[basetypes.MetaContractID])
			}
		})
	}
}
