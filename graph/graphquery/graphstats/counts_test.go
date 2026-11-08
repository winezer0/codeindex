package graphstats

import (
	"reflect"
	"testing"
)

// TestTopCountsPreservesDeterministicFrequencySelection checks limits and tie handling.
func TestTopCountsPreservesDeterministicFrequencySelection(t *testing.T) {
	for _, test := range []struct {
		name  string
		limit int
		want  map[string]int
	}{
		{name: "zero", want: map[string]int{}},
		{name: "negative", limit: -1, want: map[string]int{}},
		{name: "frequency and tie", limit: 2, want: map[string]int{"high": 3, "a": 1}},
		{name: "all", limit: 5, want: map[string]int{"high": 3, "a": 1, "z": 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := TopCounts(map[string]int{"z": 1, "a": 1, "high": 3}, test.limit); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("top counts=%v want=%v", got, test.want)
			}
		})
	}
}
