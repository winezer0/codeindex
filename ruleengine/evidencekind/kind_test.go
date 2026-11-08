package evidencekind

import "testing"

// TestValid keeps confirmation kinds explicit and rejects obsolete spellings.
func TestValid(t *testing.T) {
	for _, test := range []struct {
		kind  Kind
		valid bool
	}{
		{Data, true}, {Call, true}, {State, true}, {Resource, true}, {Config, true}, {Secret, true},
		{"", false}, {"boundary", false}, {"data_flow", false}, {"configuration", false}, {"other", false},
	} {
		t.Run(string(test.kind), func(t *testing.T) {
			if got := Valid(test.kind); got != test.valid {
				t.Fatalf("Valid(%q)=%t, want %t", test.kind, got, test.valid)
			}
		})
	}
}
