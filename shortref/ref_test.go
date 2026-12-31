package shortref

import (
	"errors"
	"math"
	"testing"
)

// TestRoundTrip verifies exact wire values across kinds and ordinal boundaries.
func TestRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		wire    string
		kind    Kind
		ordinal int64
	}{
		{"N1", Node, 1}, {"NZ", Node, 35}, {"N10", Node, 36},
		{"N1NJCHS", Node, 100000000}, {"N1NJCH5", Node, 99999977},
		{"P1Y2P0IJ32E8E7", Path, math.MaxInt64},
		{"U1", Endpoint, 1}, {"E1", Evidence, 1}, {"B1", Block, 1},
	} {
		t.Run(tc.wire, func(t *testing.T) {
			got, err := Encode(tc.kind, tc.ordinal)
			if err != nil || got != tc.wire {
				t.Fatalf("Encode: got %q, %v; want %q", got, err, tc.wire)
			}
			ordinal, err := Decode(tc.wire, tc.kind)
			if err != nil || ordinal != tc.ordinal {
				t.Fatalf("Decode: got %d, %v; want %d", ordinal, err, tc.ordinal)
			}
		})
	}
}

// TestInvalid verifies that decoding rejects aliases and cross-kind input.
func TestInvalid(t *testing.T) {
	for _, ref := range []string{"", "N", "N0", "N01", "n1", "Nz", "N+1",
		"N-1", "N1_", "N1 ", "N1Y2P0IJ32E8E8", "N00000000000001", "P1"} {
		t.Run(ref, func(t *testing.T) {
			if n, err := Decode(ref, Node); n != 0 || !errors.Is(err, ErrInvalid) {
				t.Fatalf("Decode: got %d, %v", n, err)
			}
		})
	}
	if _, err := Decode("X1", 'X'); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Decode unknown kind: %v", err)
	}
	for _, ordinal := range []int64{0, -1} {
		if _, err := Encode(Node, ordinal); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Encode(%d): %v", ordinal, err)
		}
	}
}
