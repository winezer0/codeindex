package fileops

import "testing"

// TestRenderSourceCoordinates preserves original coordinates and unknown positions.
func TestRenderSourceCoordinates(t *testing.T) {
	for _, test := range []struct {
		name     string
		start    int
		numbered bool
		want     string
	}{
		{"first source line", 1, true, "1 | a\n2 | b"},
		{"source excerpt", 20, true, "20 | a\n21 | b"},
		{"disabled", 20, false, "a\nb"},
		{"unknown", 0, true, "a\nb"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := RenderSource("a\nb", test.start, test.numbered); got != test.want {
				t.Fatalf("got=%q want=%q", got, test.want)
			}
		})
	}
}
