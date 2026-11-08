package severity

import (
	"reflect"
	"testing"
)

// TestLevelsAndRank checks the complete public ordering and invalid inputs.
func TestLevelsAndRank(t *testing.T) {
	want := []Level{Critical, High, Medium, Low, Info}
	if got := Levels(); !reflect.DeepEqual(got, want) {
		t.Fatalf("levels = %v, want %v", got, want)
	}
	for index, level := range want {
		t.Run(string(level), func(t *testing.T) {
			if rank, ok := Rank(level); !ok || rank != index {
				t.Fatalf("rank = %d, %v; want %d, true", rank, ok, index)
			}
		})
	}
	for _, invalid := range []Level{"", "HIGH", "invalid"} {
		if rank, ok := Rank(invalid); ok || rank != 0 {
			t.Fatalf("invalid %q rank = %d, %v", invalid, rank, ok)
		}
	}
	levels := Levels()
	levels[0] = Info
	if got := Levels(); !reflect.DeepEqual(got, want) {
		t.Fatalf("caller mutation changed levels: %v", got)
	}
}
