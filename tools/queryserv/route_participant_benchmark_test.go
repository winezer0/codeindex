package queryserv

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// BenchmarkRouteParticipantsProjection measures typed and persisted query projection costs.
func BenchmarkRouteParticipantsProjection(b *testing.B) {
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"typed", []basetypes.RouteParticipant{{Expression: "auth", Role: basetypes.RouteParticipantRoleMiddleware, Position: 1}, {Expression: "serve", Role: basetypes.RouteParticipantRoleHandler, Position: 2}}},
		{"persisted", []any{map[string]any{"expression": "auth", "role": basetypes.RouteParticipantRoleMiddleware, "position": float64(1)}, map[string]any{"expression": "serve", "role": basetypes.RouteParticipantRoleHandler, "position": float64(2)}}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			node := &basetypes.Node{Meta: map[string]any{basetypes.MetaRouteParticipants: tc.value}}
			b.ReportAllocs()
			for b.Loop() {
				participants, state := routeParticipants(node)
				if len(participants) != 2 || state != basetypes.RouteParticipantStatePartial {
					b.Fatal("invalid participant projection")
				}
			}
		})
	}
}
