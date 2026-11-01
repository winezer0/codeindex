package queryserv

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestRouteParticipantsKeepsDecodedOrder verifies typed and persisted metadata projections.
func TestRouteParticipantsKeepsDecodedOrder(t *testing.T) {
	want := []basetypes.RouteParticipant{{Expression: "auth", Kind: basetypes.RouteParticipantArgument, Position: 1, Line: 2, Column: 3}, {Expression: "...handlers", Kind: basetypes.RouteParticipantUnknown, Position: 2, Line: 2, Column: 9}, {Expression: "auth", Kind: basetypes.RouteParticipantArgument, Position: 3, Line: 2, Column: 22}}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		value any
		state string
	}{{"typed", want, basetypes.RouteParticipantStatePartial}, {"decoded", decoded, basetypes.RouteParticipantStatePartial}, {"invalid", "bad", basetypes.RouteParticipantStateUnknown}} {
		t.Run(tc.name, func(t *testing.T) {
			got, state := routeParticipants(&basetypes.Node{Meta: map[string]any{basetypes.MetaRouteParticipants: tc.value}})
			if state != tc.state {
				t.Fatalf("state = %q", state)
			}
			if tc.state == basetypes.RouteParticipantStatePartial && !reflect.DeepEqual(got, want) {
				t.Fatalf("participants = %#v", got)
			}
		})
	}
	got, state := routeParticipants(&basetypes.Node{Meta: map[string]any{basetypes.MetaRouteParticipantState: basetypes.RouteParticipantStateConflict, basetypes.MetaRouteParticipants: want}})
	if got != nil || state != basetypes.RouteParticipantStateConflict {
		t.Fatalf("conflict = %#v, %q", got, state)
	}
}

// TestRouteMiddlewareCandidatesRespectScope excludes unrelated same-name declarations.
func TestRouteMiddlewareCandidatesRespectScope(t *testing.T) {
	route := &basetypes.Node{WorkspaceID: "workspace", ProjectID: "project", RepoPrefix: "repo", Meta: map[string]any{
		basetypes.MetaRouteParticipantState:        basetypes.RouteParticipantStateConflict,
		basetypes.MetaRouteParticipantAlternatives: [][]basetypes.RouteParticipant{{{Expression: "auth", Kind: basetypes.RouteParticipantCandidate, Role: basetypes.RouteParticipantRoleMiddleware}}},
	}}
	owned := &basetypes.Node{ID: "owned", Name: "auth", FilePath: "hooks.go", WorkspaceID: "workspace", ProjectID: "project", RepoPrefix: "repo", ScopeID: "allowed"}
	nodes := []*basetypes.Node{nil, owned}
	for _, field := range []string{"workspace", "project", "repo", "scope", "path"} {
		other := *owned
		other.ID = field
		switch field {
		case "workspace":
			other.WorkspaceID = "other"
		case "project":
			other.ProjectID = "other"
		case "repo":
			other.RepoPrefix = "other"
		case "scope":
			other.ScopeID = "other"
		case "path":
			other.FilePath = "excluded.go"
		}
		nodes = append(nodes, &other)
	}
	got := routeMiddlewareNodes(route, nodes, map[string]struct{}{"hooks.go": {}}, toolscontract.ScopeFilter{ScopeID: "allowed"})
	if len(got) != 1 || got[0].ID != owned.ID {
		t.Fatalf("middleware candidates = %#v", got)
	}
}

// TestRouteParticipantAlternativesKeepsConflictEvidence verifies nested persisted observations.
func TestRouteParticipantAlternativesKeepsConflictEvidence(t *testing.T) {
	want := [][]basetypes.RouteParticipant{{{Expression: "auth", Position: 1}}, {{Expression: "serve", Position: 1}}}
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var persisted any
	if err := json.Unmarshal(encoded, &persisted); err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{want, persisted} {
		node := &basetypes.Node{Meta: map[string]any{basetypes.MetaContractMeta: map[string]any{basetypes.MetaRouteParticipantState: basetypes.RouteParticipantStateConflict, basetypes.MetaRouteParticipantAlternatives: value}}}
		got := routeParticipantAlternatives(node)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("alternatives=%#v", got)
		}
		participants, state := routeParticipants(node)
		if participants != nil || state != basetypes.RouteParticipantStateConflict {
			t.Fatalf("participants=%#v state=%q", participants, state)
		}
	}
	if routeParticipantAlternatives(nil) != nil {
		t.Fatal("nil route returned evidence")
	}
}
