package graph_store

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestEdgeQueryOrderKey fixes the storage order shared by structured and adjacency discovery.
func TestEdgeQueryOrderKey(t *testing.T) {
	edge := &basetypes.Edge{From: "from", To: "to", Kind: basetypes.EdgeCalls, SourceFile: "file.go", Alias: "alias"}
	if got := EdgeQueryOrderKey(edge); got != "from\x00to\x00calls\x00file.go\x0000000000000000000000\x0000000000000000000000\x00alias\x00\x00\x00from\x00to\x00calls\x00file.go\x000\x000\x00\x00\x00" {
		t.Fatalf("edge order=%q", got)
	}
}

// TestEdgeQueryOrderUsesNumericCoordinates keeps repeated occurrences and slots deterministic.
func TestEdgeQueryOrderUsesNumericCoordinates(t *testing.T) {
	first := &basetypes.Edge{From: "from", To: "to", Kind: basetypes.EdgeArgOf, Line: 2, SourceCol: 3, Meta: map[string]any{basetypes.MetaArgIndex: 1}}
	later := *first
	later.Line = 10
	if EdgeQueryOrderKey(first) >= EdgeQueryOrderKey(&later) {
		t.Fatal("source lines were ordered lexically")
	}
	later = *first
	later.SourceCol = 10
	if EdgeQueryOrderKey(first) >= EdgeQueryOrderKey(&later) {
		t.Fatal("source columns were ordered lexically")
	}
	later = *first
	later.Meta = map[string]any{basetypes.MetaArgIndex: 2}
	if EdgeQueryOrderKey(first) >= EdgeQueryOrderKey(&later) {
		t.Fatal("distinct argument slots were collapsed")
	}
}
