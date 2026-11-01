package synthesis

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestMergeRouteParticipantsPreservesConflicts prevents later facts from hiding ambiguity.
func TestMergeRouteParticipantsPreservesConflicts(t *testing.T) {
	first := []basetypes.RouteParticipant{{Expression: "auth", Position: 1}}
	second := []basetypes.RouteParticipant{{Expression: "other", Position: 1}}
	dst := map[string]any{basetypes.MetaRouteParticipants: first}
	mergeRouteParticipants(dst, map[string]any{basetypes.MetaRouteParticipants: first})
	if dst[basetypes.MetaRouteParticipantState] != basetypes.RouteParticipantStatePartial {
		t.Fatalf("identical state: %#v", dst)
	}
	mergeRouteParticipants(dst, map[string]any{basetypes.MetaRouteParticipants: second})
	mergeRouteParticipants(dst, map[string]any{basetypes.MetaRouteParticipants: first})
	if dst[basetypes.MetaRouteParticipantState] != basetypes.RouteParticipantStateConflict || dst[basetypes.MetaRouteParticipants] != nil {
		t.Fatalf("conflict state: %#v", dst)
	}
	alternatives := basetypes.DecodeRouteParticipantAlternatives(dst[basetypes.MetaRouteParticipantAlternatives])
	if len(alternatives) != 2 || alternatives[0][0].Expression != "auth" || alternatives[1][0].Expression != "other" {
		t.Fatalf("alternatives = %#v", alternatives)
	}
}
