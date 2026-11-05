package dataflow

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/valueflow"
)

// TestReachingLocationStateConfiguredLimits prevents Phase3 from silently applying larger defaults.
func TestReachingLocationStateConfiguredLimits(t *testing.T) {
	var writes []*basetypes.Node
	for index, field := range []string{"first", "second"} {
		writes = append(writes, &basetypes.Node{ID: field, FilePath: "flow.go", StartLine: index + 1, StartCol: 1,
			Meta: (basetypes.ValueBinding{ObjectID: "box", OwnerID: "owner", Field: field, Access: basetypes.ValueAccessWrite}).Metadata()})
	}
	limits := valueflow.DefaultLimits()
	limits.MaxLocations = 1
	state, err := reachingLocationState(writes, nil, &basetypes.Edge{SourceFile: "flow.go", Line: 10, SourceCol: 1}, limits)
	if err != nil || !state.Truncated() {
		t.Fatalf("configured location limit ignored: error=%v", err)
	}
	limits.MaxValues = 0
	if _, err := reachingLocationState(writes, nil, &basetypes.Edge{}, limits); err == nil {
		t.Fatal("invalid state policy was accepted")
	}
}

// TestReachingLocationStateReplaysPersistedAliases preserves conditional identities before actual calls.
func TestReachingLocationStateReplaysPersistedAliases(t *testing.T) {
	write := &basetypes.Node{ID: "input", FilePath: "flow.py", StartLine: 3, StartCol: 1,
		Meta: (basetypes.ValueBinding{ObjectID: "first", OwnerID: "owner", Field: "value", Access: basetypes.ValueAccessWrite}).Metadata()}
	reference := &basetypes.Node{FilePath: "flow.py", StartLine: 5, StartCol: 1, Meta: map[string]any{
		basetypes.MetaMemoryLocation: "second", basetypes.MetaCallerCallable: "owner", basetypes.MetaValuePossibleObjects: []string{"first", "second"},
	}}
	encoded, err := json.Marshal(reference)
	if err != nil {
		t.Fatal(err)
	}
	var persisted basetypes.Node
	if err := json.Unmarshal(encoded, &persisted); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		line    int
		reaches bool
	}{{4, false}, {8, true}} {
		state, stateErr := reachingLocationState([]*basetypes.Node{write}, []*basetypes.Node{&persisted}, &basetypes.Edge{SourceFile: "flow.py", Line: test.line, SourceCol: 5}, valueflow.DefaultLimits())
		if stateErr != nil {
			t.Fatal(stateErr)
		}
		got := state.Read(valueflow.Location{ObjectID: "second", OwnerID: "owner", Field: "value"})
		if test.reaches && !reflect.DeepEqual(got, []valueflow.Value{{ID: "input", Candidate: true}}) || !test.reaches && len(got) != 0 {
			t.Fatalf("alias replay at line %d: %+v", test.line, got)
		}
	}
}

// TestObjectAtLocationCall preserves reference rebinding order and file boundaries.
func TestObjectAtLocationCall(t *testing.T) {
	call := &basetypes.Edge{From: "argument", SourceFile: "flow.py", Line: 10, SourceCol: 20}
	for _, test := range []struct {
		name     string
		bindings []*basetypes.Node
		want     string
	}{
		{"unbound", nil, "argument"},
		{"latest before call", []*basetypes.Node{
			{FilePath: "flow.py", StartLine: 10, StartCol: 10, Meta: map[string]any{basetypes.MetaMemoryLocation: "latest"}},
			{FilePath: "flow.py", StartLine: 3, StartCol: 1, Meta: map[string]any{basetypes.MetaMemoryLocation: "old"}},
			{FilePath: "other.py", StartLine: 9, StartCol: 1, Meta: map[string]any{basetypes.MetaMemoryLocation: "other-file"}},
			{FilePath: "flow.py", StartLine: 10, StartCol: 21, Meta: map[string]any{basetypes.MetaMemoryLocation: "later"}},
		}, "latest"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := objectAtLocationCall(test.bindings, call); got != test.want {
				t.Fatalf("object=%q want=%q", got, test.want)
			}
		})
	}
}

// TestReachingLocationState verifies source ordering, field separation and constant overwrites.
func TestReachingLocationState(t *testing.T) {
	location := valueflow.Location{ObjectID: "box", OwnerID: "owner", Field: "Value"}
	write := func(id string, line int, candidate bool) *basetypes.Node {
		return &basetypes.Node{ID: id, FilePath: "flow.go", StartLine: line, StartCol: 2,
			Meta: (basetypes.ValueBinding{ObjectID: "box", OwnerID: "owner", Field: "Value", Access: basetypes.ValueAccessWrite, Candidate: candidate}).Metadata()}
	}
	for _, test := range []struct {
		name   string
		writes []*basetypes.Node
		want   []valueflow.Value
	}{
		{"before call", []*basetypes.Node{write("later", 11, false), write("input", 4, false)}, []valueflow.Value{{ID: "input"}}},
		{"constant kill", []*basetypes.Node{write("input", 4, false), write("constant", 5, false)}, []valueflow.Value{{ID: "constant"}}},
		{"conditional", []*basetypes.Node{write("input", 4, false), write("conditional", 5, true)}, []valueflow.Value{{ID: "conditional", Candidate: true}, {ID: "input", Candidate: true}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, stateErr := reachingLocationState(test.writes, nil, &basetypes.Edge{SourceFile: "flow.go", Line: 10, SourceCol: 5}, valueflow.DefaultLimits())
			if stateErr != nil {
				t.Fatal(stateErr)
			}
			if got := state.Read(location); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("values=%+v want=%+v", got, test.want)
			}
			other := location
			other.Field = "Other"
			if got := state.Read(other); len(got) != 0 {
				t.Fatalf("distinct field values=%+v", got)
			}
		})
	}
}
