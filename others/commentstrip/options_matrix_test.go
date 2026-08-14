package commentstrip

import (
	"fmt"
	"strings"
	"testing"
)

func TestStripPreservationOptionMatrix(t *testing.T) {
	input := "/// docs\n// TODO: fix\n//go:build linux\n// ordinary\nvalue\n"
	for mask := 0; mask < 8; mask++ {
		mask := mask
		t.Run(fmt.Sprintf("mask-%d", mask), func(t *testing.T) {
			opts := Options{
				PreserveDocComments:    mask&1 != 0,
				PreserveMarkedComments: mask&2 != 0,
				PreserveDirectives:     mask&4 != 0,
			}
			got := mustStrip(t, input, "go", opts)
			assertCommentPresence(t, got, "/// docs", opts.PreserveDocComments)
			assertCommentPresence(t, got, "TODO: fix", opts.PreserveMarkedComments)
			assertCommentPresence(t, got, "//go:build linux", opts.PreserveDirectives)
			if strings.Contains(got, "ordinary") {
				t.Fatalf("ordinary comment survived: %q", got)
			}
		})
	}
}

func assertCommentPresence(t *testing.T, source, marker string, want bool) {
	t.Helper()
	if strings.Contains(source, marker) != want {
		t.Fatalf("comment %q presence = %v, want %v; source = %q", marker, strings.Contains(source, marker), want, source)
	}
}
