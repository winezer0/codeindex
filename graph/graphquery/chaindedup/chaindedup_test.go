package chaindedup

import "testing"

func TestPathIDIgnoresAdjacentDuplicateNodes(t *testing.T) {
	if got, want := PathID([]string{"a", "a", "b"}), PathID([]string{"a", "b"}); got != want {
		t.Fatalf("PathID() = %q, want %q", got, want)
	}
}

func TestCandidateBudget(t *testing.T) {
	if got := CandidateBudget(20, 4, 500); got != 80 {
		t.Fatalf("CandidateBudget() = %d, want 80", got)
	}
	if got := CandidateBudget(200, 4, 500); got != 500 {
		t.Fatalf("bounded CandidateBudget() = %d, want 500", got)
	}
	if got := CandidateBudget(0, 4, 500); got != 0 {
		t.Fatalf("invalid CandidateBudget() = %d, want 0", got)
	}
}

func TestRetainAllUsesGroupAndPathIdentity(t *testing.T) {
	indexes, err := Retain([]Candidate{
		{Nodes: []string{"a", "b"}, GroupKey: "rule-a", Confidence: 0.8, StableKey: "z"},
		{Nodes: []string{"a", "b"}, GroupKey: "rule-a", Confidence: 0.9, StableKey: "a"},
		{Nodes: []string{"a", "b"}, GroupKey: "rule-b", Confidence: 0.9, StableKey: "b"},
	}, RetentionSemanticDedup)
	if err != nil || len(indexes) != 2 || indexes[0] != 1 || indexes[1] != 2 {
		t.Fatalf("Retain() = %v, %v", indexes, err)
	}
}

func TestRetainConservativeHandlesContainmentAndConfidence(t *testing.T) {
	indexes, err := Retain([]Candidate{
		{Nodes: []string{"a", "b"}, Confidence: 0.8, StableKey: "short"},
		{Nodes: []string{"a", "b", "c"}, Confidence: 0.8, StableKey: "long"},
		{Nodes: []string{"x", "b"}, Confidence: 0.9, StableKey: "other"},
	}, RetentionCoveredPathDedup)
	if err != nil || len(indexes) != 2 {
		t.Fatalf("Retain() = %v, %v", indexes, err)
	}
	for _, index := range indexes {
		if index == 0 {
			t.Fatal("weaker contained short path was retained")
		}
	}

	indexes, err = Retain([]Candidate{
		{Nodes: []string{"a", "b"}, Confidence: 0.9, StableKey: "short"},
		{Nodes: []string{"a", "b", "c"}, Confidence: 0.8, StableKey: "long"},
	}, RetentionCoveredPathDedup)
	if err != nil || len(indexes) != 2 {
		t.Fatalf("higher-confidence short path result = %v, %v", indexes, err)
	}
}

func TestRetainBestPrefersShorterPathOnEqualConfidence(t *testing.T) {
	indexes, err := Retain([]Candidate{
		{Nodes: []string{"a", "b", "c"}, GroupKey: "source\x00sink", Confidence: 0.9, StableKey: "long"},
		{Nodes: []string{"a", "c"}, GroupKey: "source\x00sink", Confidence: 0.9, StableKey: "short"},
	}, RetentionHighestConfidence)
	if err != nil || len(indexes) != 1 || indexes[0] != 1 {
		t.Fatalf("Retain() = %v, %v; want the shorter path", indexes, err)
	}
}

func TestRetainOrderingIsIndependentOfInputOrder(t *testing.T) {
	first := []Candidate{
		{Nodes: []string{"a", "b"}, Confidence: 0.8, StableKey: "short"},
		{Nodes: []string{"a", "b", "c"}, Confidence: 0.8, StableKey: "long"},
		{Nodes: []string{"x", "y"}, Confidence: 0.9, StableKey: "other"},
	}
	second := []Candidate{first[2], first[0], first[1]}
	firstIndexes, firstErr := Retain(first, RetentionCoveredPathDedup)
	secondIndexes, secondErr := Retain(second, RetentionCoveredPathDedup)
	if firstErr != nil || secondErr != nil {
		t.Fatalf("Retain() errors = %v, %v", firstErr, secondErr)
	}
	firstKeys := make([]string, 0, len(firstIndexes))
	for _, index := range firstIndexes {
		firstKeys = append(firstKeys, first[index].StableKey)
	}
	secondKeys := make([]string, 0, len(secondIndexes))
	for _, index := range secondIndexes {
		secondKeys = append(secondKeys, second[index].StableKey)
	}
	if len(firstKeys) != len(secondKeys) {
		t.Fatalf("retained lengths differ: %v vs %v", firstKeys, secondKeys)
	}
	for index := range firstKeys {
		if firstKeys[index] != secondKeys[index] {
			t.Fatalf("retained order differs: %v vs %v", firstKeys, secondKeys)
		}
	}
}

func TestContainsConsecutiveRejectsNonContiguousPath(t *testing.T) {
	if ContainsConsecutive([]string{"a", "x", "b"}, []string{"a", "b"}) {
		t.Fatal("non-contiguous path was treated as contained")
	}
}

func TestStrictPathIDIncludesEdgeKinds(t *testing.T) {
	first := StrictPathID([]string{"a", "b"}, []string{"calls"})
	second := StrictPathID([]string{"a", "b"}, []string{"spawns"})
	if first == second {
		t.Fatalf("strict IDs must differ for different edge kinds: %q", first)
	}
	if len(first) != len("S:")+16 {
		t.Fatalf("strict ID length = %d, want %d", len(first), len("S:")+16)
	}
}

func TestRetainStrictUsesEdgeKindsAndConfidence(t *testing.T) {
	candidates := []Candidate{
		{Nodes: []string{"a", "b"}, Edges: []string{"calls"}, Confidence: 0.7, StableKey: "weak"},
		{Nodes: []string{"a", "b"}, Edges: []string{"calls"}, Confidence: 0.9, StableKey: "strong"},
		{Nodes: []string{"a", "b"}, Edges: []string{"spawns"}, Confidence: 0.99, StableKey: "different-edge"},
	}
	indexes, err := Retain(candidates, RetentionNodeEdgeDedup)
	if err != nil {
		t.Fatalf("Retain() error = %v", err)
	}
	if len(indexes) != 2 {
		t.Fatalf("Retain() indexes = %v, want two representatives", indexes)
	}
	retained := map[int]bool{}
	for _, index := range indexes {
		retained[index] = true
	}
	if !retained[1] || !retained[2] || retained[0] {
		t.Fatalf("Retain() indexes = %v, want high-confidence and different-edge paths", indexes)
	}
}

func TestRetainStrictOrderingIsIndependentOfInputOrder(t *testing.T) {
	first := []Candidate{
		{Nodes: []string{"a", "b"}, Edges: []string{"calls"}, StableKey: "z"},
		{Nodes: []string{"a", "b"}, Edges: []string{"spawns"}, StableKey: "a"},
	}
	second := []Candidate{first[1], first[0]}
	firstIndexes, firstErr := Retain(first, RetentionNodeEdgeDedup)
	secondIndexes, secondErr := Retain(second, RetentionNodeEdgeDedup)
	if firstErr != nil || secondErr != nil {
		t.Fatalf("Retain() errors = %v, %v", firstErr, secondErr)
	}
	if len(firstIndexes) != len(secondIndexes) {
		t.Fatalf("retained lengths differ: %v vs %v", firstIndexes, secondIndexes)
	}
	for index := range firstIndexes {
		if first[firstIndexes[index]].StableKey != second[secondIndexes[index]].StableKey {
			t.Fatalf("retained order differs: %v vs %v", firstIndexes, secondIndexes)
		}
	}
}
