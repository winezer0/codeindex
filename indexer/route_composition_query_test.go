package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/resolver/contracts"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestRouteCompositionQueryBackendParity verifies actual imported mounts and inherited registrations.
// This bounded registration correctness gate remains enabled in short mode.
func TestRouteCompositionQueryBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := routeRegistrationStore(t, backend)
			registry := tsmgr.NewRegistry()
			registry.RegisterAll()
			cfg := DefaultConfig()
			cfg.EnableLSP, cfg.EnableSCIP, cfg.EnableSemanticPhase, cfg.CrashIsolation = false, false, false, false
			idx, err := indexer.New(store, registry, cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			_, err = idx.IndexCtx(t.Context(), otherFixturePath("route-composition"))
			require.NoError(t, err)
			service, err := queryserv.NewService(store)
			require.NoError(t, err)
			result, err := service.QueryRoutes(t.Context(), toolscontract.RouteQueryRequest{Paths: []string{"main.js", "routes.js", "routes.go", "auth.go"}})
			require.NoError(t, err)
			found := false
			foundGo := false
			for _, route := range result.Routes {
				if route.Path == "/v1/go" {
					foundGo = true
					actual := map[string]string{}
					for _, participant := range route.Participants {
						if participant.Registration != "" {
							actual[participant.Expression] = participant.Registration
							require.Equal(t, basetypes.RouteReferenceResolved, participant.BindingState, "%#v", participant)
							if participant.Expression == "globalAuth" {
								require.Contains(t, participant.TargetID, "auth.go")
							}
						}
					}
					require.Equal(t, map[string]string{"globalAuth": basetypes.RouterOperationUse, "groupAuth": basetypes.RouterOperationGroup}, actual)
				}
				if route.Path != "/api/items" {
					continue
				}
				for _, relation := range route.Relations {
					require.Equal(t, "http::GET::/api/items", relation.FrameworkDispatchID)
				}
				found = true
				actual := map[string]string{}
				for _, participant := range route.Participants {
					if participant.Registration != basetypes.RouterOperationUse {
						continue
					}
					actual[participant.Expression] = participant.SourceFile
					if participant.Expression != "mounted" {
						require.Equal(t, basetypes.RouteReferenceResolved, participant.BindingState, "%#v", participant)
						require.NotEmpty(t, participant.TargetID)
					}
				}
				require.Equal(t, map[string]string{"localAuth": "routes.js", "globalAuth": "main.js", "mounted": "main.js"}, actual)
				require.Equal(t, basetypes.RouteParticipantStatePartial, route.ParticipantState)
			}
			require.True(t, found, "%#v", result.Routes)
			require.True(t, foundGo, "%#v", result.Routes)
			_, err = contracts.Resolve(store, contracts.Options{Context: t.Context()})
			require.NoError(t, err)
			repeated, err := service.QueryRoutes(t.Context(), toolscontract.RouteQueryRequest{Paths: []string{"main.js", "routes.js", "routes.go", "auth.go"}})
			require.NoError(t, err)
			require.Equal(t, result.Routes, repeated.Routes)
		})
	}
}
