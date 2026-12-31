package chaindedup

import "testing"

// TestPathHashContract freezes the semantic and strict path encodings.
func TestPathHashContract(t *testing.T) {
	if got := PathID([]string{"a", "b"}); got != "P:facdde7abf1eac5b301273ab2e282f79bab0100f058833a7b8bdf9f80741e149" {
		t.Fatal(got)
	}
	if got := StrictPathID([]string{"a", "b"}, []string{"call"}); got != "2N29U0ZXTDA7H" {
		t.Fatal(got)
	}
}

// TestSemanticRelationKeyBoundaries keeps graph occurrences distinct during deduplication.
func TestSemanticRelationKeyBoundaries(t *testing.T) {
	first := Candidate{
		Nodes: []string{"a", "b", "c"}, StableKey: "first",
		Relations: []Relation{{Identity: "edge:call"}, {Identity: ":return"}},
	}
	distinct := Candidate{
		Nodes: []string{"a", "b", "c"}, StableKey: "second",
		Relations: []Relation{{Identity: "edge:call:"}, {Identity: "return"}},
	}
	duplicate := first
	duplicate.StableKey = "third"
	selected, err := retainIndexes([]Candidate{first, distinct, duplicate}, policySemantic)
	if err != nil || len(selected) != 2 || selected[0] != 0 || selected[1] != 1 {
		t.Fatalf("distinct edge sequences retained as %v: %v", selected, err)
	}
}
