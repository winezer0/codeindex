package commentstrip

import (
	"strings"
	"testing"
)

func TestStripMarkupComments(t *testing.T) {
	input := "<div title=\"<!-- kept as text -->\"><!-- removed --><span>ok</span></div>"

	got := mustStrip(t, input, "html", Options{})
	if !strings.Contains(got, "title=\"<!-- kept as text -->\"") || !strings.Contains(got, "<span>ok</span>") {
		t.Fatalf("markup content was changed: %q", got)
	}
	if strings.Contains(got, "removed") {
		t.Fatalf("markup comment text survived: %q", got)
	}
}
