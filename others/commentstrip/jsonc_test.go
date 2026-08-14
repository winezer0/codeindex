package commentstrip

import (
	"strings"
	"testing"
)

func TestStripJSONCComments(t *testing.T) {
	input := "{\n  \"url\": \"https://example.test\", // removed\n  /* block */\n  \"value\": 1\n}\n"

	got := mustStrip(t, input, "jsonc", Options{})
	if !strings.Contains(got, "https://example.test") || !strings.Contains(got, "\"value\": 1") {
		t.Fatalf("JSONC content was changed: %q", got)
	}
	if strings.Contains(got, "removed") || strings.Contains(got, "block") {
		t.Fatalf("JSONC comment text survived: %q", got)
	}
	if strings.Count(got, "\n") != strings.Count(input, "\n") {
		t.Fatalf("JSONC line count changed: got %d, want %d", strings.Count(got, "\n"), strings.Count(input, "\n"))
	}
}
