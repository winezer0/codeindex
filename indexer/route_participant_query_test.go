package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestRouteParticipantQueryBackendParity exercises real parser facts through both stores.
// This registration correctness gate remains enabled in short mode.
func TestRouteParticipantQueryBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := routeRegistrationStore(t, backend)
			registry := tsmgr.NewRegistry()
			registry.RegisterAll()
			idx, err := indexer.New(store, registry, DefaultConfig(), nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			_, err = idx.IndexCtx(t.Context(), otherFixturePath("route-registration"))
			require.NoError(t, err)
			service, err := queryserv.NewService(store)
			require.NoError(t, err)
			result, err := service.QueryRoutes(t.Context(), toolscontract.RouteQueryRequest{Paths: []string{"app.js"}})
			require.NoError(t, err)
			found := map[string]bool{}
			for _, route := range result.Routes {
				if route.Path != "/same" || len(route.Participants) != 1 {
					continue
				}
				participant := route.Participants[0]
				require.Equal(t, "app.js", participant.SourceFile)
				require.Equal(t, basetypes.RouteReferenceResolved, participant.BindingState)
				require.NotEmpty(t, participant.TargetID)
				require.Equal(t, basetypes.RouteParticipantStatePartial, route.ParticipantState)
				require.Equal(t, basetypes.RouteParticipantRoleUnknown, participant.Role)
				require.Equal(t, 1, participant.Position)
				found[participant.Expression] = true
			}
			require.Equal(t, map[string]bool{"first": true, "second": true}, found)
		})
	}
}
