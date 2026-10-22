package callresolution

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

type nameIndexFixture struct {
	bindings []NameBinding
	units    map[string][]*basetypes.Node
	names    map[string][]*basetypes.Node
}

// TestResolveNameKeepsImportedAmbiguity prevents a weaker local fallback from hiding import conflicts.
func TestResolveNameKeepsImportedAmbiguity(t *testing.T) {
	first := &basetypes.Node{ID: "first", UnitID: "first-unit"}
	second := &basetypes.Node{ID: "second", UnitID: "second-unit"}
	local := &basetypes.Node{ID: "local", UnitID: "local-unit"}
	index := nameIndexFixture{
		bindings: []NameBinding{{TargetUnitID: first.UnitID}, {TargetUnitID: second.UnitID}},
		units: map[string][]*basetypes.Node{
			"first-unit\x00len": {first}, "second-unit\x00len": {second}, "local-unit\x00len": {local},
		},
	}
	got := ResolveName(NameRequest{Target: "len", Caller: local, Index: index})
	require.Equal(t, MatchImportedUnit, got.Match)
	require.Nil(t, got.Candidate)
	require.Equal(t, []*basetypes.Node{first, second}, got.Candidates)
	require.Empty(t, got.UnitID)
}

func (fixture nameIndexFixture) BindingsFor(*basetypes.Node) []NameBinding {
	return fixture.bindings
}
func (fixture nameIndexFixture) NodesInUnit(unitID, name string) []*basetypes.Node {
	return fixture.units[unitID+"\x00"+name]
}
func (fixture nameIndexFixture) NodesNamed(name string) []*basetypes.Node { return fixture.names[name] }

// TestResolveName verifies evidence precedence and ambiguity preservation.
func TestResolveName(t *testing.T) {
	imported := &basetypes.Node{ID: "imported", UnitID: "dependency"}
	localA := &basetypes.Node{ID: "local-a", UnitID: "local"}
	localB := &basetypes.Node{ID: "local-b", UnitID: "local"}
	index := nameIndexFixture{
		bindings: []NameBinding{{TargetUnitID: "dependency"}},
		units:    map[string][]*basetypes.Node{"dependency\x00run": {imported}, "local\x00ambiguous": {localA, localB}},
		names:    map[string][]*basetypes.Node{"global": {localA}},
	}
	tests := []struct {
		name, target string
		caller       *basetypes.Node
		wantMatch    NameMatch
		wantID       string
		wantCount    int
	}{
		{name: "imported", target: "run", caller: &basetypes.Node{UnitID: "local"}, wantMatch: MatchImportedUnit, wantID: "imported", wantCount: 1},
		{name: "current ambiguous", target: "ambiguous", caller: &basetypes.Node{UnitID: "local"}, wantMatch: MatchCurrentUnit, wantCount: 2},
		{name: "global", target: "global", caller: &basetypes.Node{UnitID: "local"}, wantMatch: MatchGlobalName, wantCount: 1},
		{name: "missing", target: "missing", caller: &basetypes.Node{UnitID: "local"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveName(NameRequest{Target: test.target, Caller: test.caller, Index: index})
			if got.Match != test.wantMatch || len(got.Candidates) != test.wantCount || (got.Candidate != nil && got.Candidate.ID != test.wantID) {
				t.Fatalf("ResolveName() = %#v", got)
			}
		})
	}
}
