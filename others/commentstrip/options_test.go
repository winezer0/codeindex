package commentstrip

import (
	"strings"
	"testing"
)

func TestStripPreservationOptions(t *testing.T) {
	input := "/// docs\n// TODO: fix\n//go:build linux\n// custom: keep\nfunc f() {}\n"
	opts := Options{
		PreserveDocComments:    true,
		PreserveMarkedComments: true,
		PreserveDirectives:     true,
		PreserveKeywords:       []string{"custom: keep"},
	}

	got := mustStrip(t, input, "go", opts)
	if got != input {
		t.Fatalf("all configured comments should be preserved: got %q, want %q", got, input)
	}
}

func TestStripPreservesLineCountAndTokenSeparation(t *testing.T) {
	input := "a/* comment */b\n// comment\nc\n"

	got := mustStrip(t, input, "c", Options{})
	if strings.Count(got, "\n") != strings.Count(input, "\n") {
		t.Fatalf("line count changed: got %d, want %d", strings.Count(got, "\n"), strings.Count(input, "\n"))
	}
	if !strings.Contains(got, "a             b") {
		t.Fatalf("comment removal merged tokens: %q", got)
	}
}
