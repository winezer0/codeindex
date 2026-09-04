package graphquery

import (
	"reflect"
	"testing"
)

func TestResolutionStatesContract(t *testing.T) {
	want := []ResolutionState{StateResolved, StateCandidate, StateUnresolved}
	if got := ResolutionStates(); !reflect.DeepEqual(got, want) {
		t.Fatalf("ResolutionStates() = %#v, want %#v", got, want)
	}
	for _, state := range want {
		if !IsResolutionState(state) {
			t.Errorf("IsResolutionState(%q) = false", state)
		}
	}
	if IsResolutionState(ResolutionState("unsupported")) {
		t.Fatal("unsupported state must not satisfy the public contract")
	}
}
