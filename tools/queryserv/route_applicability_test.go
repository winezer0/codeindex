package queryserv

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestExcludedMiddlewareRetainsUnknownAlternatives checks legacy context candidates against all bound observations.
func TestExcludedMiddlewareRetainsUnknownAlternatives(t *testing.T) {
	excluded := basetypes.RouteParticipant{Role: basetypes.RouteParticipantRoleMiddleware, TargetID: "auth", BindingState: basetypes.RouteReferenceResolved, Applicability: basetypes.RouteApplicabilityExcluded}
	unknown := excluded
	unknown.Applicability = basetypes.RouteApplicabilityUnknown
	unresolved := excluded
	unresolved.BindingState = basetypes.RouteReferenceUnresolved
	handler := excluded
	handler.Role = basetypes.RouteParticipantRoleHandler
	for _, test := range []struct {
		name         string
		participants []basetypes.RouteParticipant
		alternatives [][]basetypes.RouteParticipant
		want         []string
	}{
		{"all excluded", []basetypes.RouteParticipant{excluded}, nil, []string{"other"}},
		{"unknown registration", []basetypes.RouteParticipant{excluded, unknown}, nil, []string{"auth", "other"}},
		{"conflicting unknown branch", []basetypes.RouteParticipant{excluded}, [][]basetypes.RouteParticipant{{unknown}}, []string{"auth", "other"}},
		{"unresolved identity", []basetypes.RouteParticipant{unresolved}, nil, []string{"auth", "other"}},
		{"mixed unresolved identity", []basetypes.RouteParticipant{excluded, unresolved}, nil, []string{"auth", "other"}},
		{"handler is not middleware", []basetypes.RouteParticipant{handler}, nil, []string{"auth", "other"}},
		{"legacy only", nil, nil, []string{"auth", "other"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			route := toolscontract.RouteInfo{Middleware: []toolscontract.NodeInfo{{ID: "auth"}, {ID: "other"}}, Participants: test.participants, ParticipantAlternatives: test.alternatives}
			filterExcludedMiddleware(&route)
			var actual []string
			for _, node := range route.Middleware {
				actual = append(actual, node.ID)
			}
			require.Equal(t, test.want, actual)
		})
	}
}

// TestRouteApplicabilityKeepsUncertainRegistrations verifies only proven static exclusions are annotated.
func TestRouteApplicabilityKeepsUncertainRegistrations(t *testing.T) {
	for _, test := range []struct {
		name, framework, path, scope, file, router, want string
		line                                             int
	}{
		{"literal mismatch", basetypes.FrameworkExpress, "/public", "/admin", "app.js", "app", basetypes.RouteApplicabilityExcluded, 1},
		{"boundary mismatch", basetypes.FrameworkExpress, "/administrator", "/admin", "app.js", "app", basetypes.RouteApplicabilityExcluded, 1},
		{"matching child", basetypes.FrameworkExpress, "/admin/users", "/admin", "app.js", "app", basetypes.RouteApplicabilityUnknown, 1},
		{"case insensitive", basetypes.FrameworkExpress, "/admin", "/ADMIN", "app.js", "app", basetypes.RouteApplicabilityUnknown, 1},
		{"pattern", basetypes.FrameworkExpress, "/public", "/:prefix", "app.js", "app", basetypes.RouteApplicabilityUnknown, 1},
		{"other mount", basetypes.FrameworkExpress, "/public", "/admin", "main.js", "app", basetypes.RouteApplicabilityUnknown, 1},
		{"other router", basetypes.FrameworkExpress, "/public", "/admin", "app.js", "child", basetypes.RouteApplicabilityUnknown, 1},
		{"gin later", basetypes.FrameworkGin, "/public", "", "app.js", "app", basetypes.RouteApplicabilityExcluded, 30},
		{"fastify deferred", basetypes.FrameworkFastify, "/public", "", "app.js", "app", basetypes.RouteApplicabilityUnknown, 30},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, kind := range []basetypes.NodeKind{basetypes.KindEvent, basetypes.KindContract} {
				route := &basetypes.Node{Kind: kind, FilePath: "app.js", StartLine: 20, Meta: map[string]any{basetypes.MetaFramework: test.framework, basetypes.MetaRouterSymbol: "app"}}
				if kind == basetypes.KindContract {
					route.Meta = map[string]any{basetypes.MetaContractMeta: route.Meta}
				}
				participants := []basetypes.RouteParticipant{{Expression: "auth", Registration: basetypes.RouterOperationUse, SourceFile: test.file, ScopeRouter: test.router, ScopePath: test.scope, RegistrationLine: test.line}}
				projectRouteApplicability(route, test.path, participants)
				require.Equal(t, test.want, participants[0].Applicability)
				require.Equal(t, "auth", participants[0].Expression)
			}
		})
	}
}
