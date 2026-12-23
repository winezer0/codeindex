package chaindedup

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestEntryAndChainStagesPreserveBranches checks explicit stage index mapping and compression.
func TestEntryAndChainStagesPreserveBranches(t *testing.T) {
	route, handler := entryPrefixCandidates()
	event := route
	event.RootKind, event.Canonical, event.StableKey = basetypes.KindEvent, false, "event"
	event.Nodes = append([]string(nil), route.Nodes...)
	event.Nodes[0] = "event"
	other := route
	other.Nodes = append([]string(nil), route.Nodes...)
	other.Nodes[2] = "interface"
	other.Occurrences = []string{"registration", "main.go:16:2:interface", "interface.go:10:2:sink"}
	other.StableKey, other.Confidence = "interface", 0.9
	inputs := []EntryCandidate{handler, event, other, route}
	before, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	entries := RetainEntries(inputs)
	wantEntries := []EntrySelection{{Primary: 2}, {Primary: 3, Alternatives: []int{0, 1}}}
	if !reflect.DeepEqual(entries, wantEntries) {
		t.Fatalf("RetainEntries() = %+v, want %+v", entries, wantEntries)
	}
	var chains []Candidate
	var entryInputs []EntryCandidate
	for _, selected := range entries {
		original := inputs[selected.Primary]
		entryInputs = append(entryInputs, original)
		chains = append(chains, Candidate{Nodes: original.Nodes, Edges: original.Edges,
			GroupKey: original.GroupKey, Confidence: original.Confidence, StableKey: original.StableKey})
	}
	for _, test := range []struct {
		policy    RetentionPolicy
		want      []int
		originals []int
	}{
		{RetentionSemanticDedup, []int{0, 1}, []int{2, 3}},
		{RetentionNodeEdgeDedup, []int{0, 1}, []int{2, 3}},
		{RetentionCoveredPathDedup, []int{0, 1}, []int{2, 3}},
		// HighestConfidence intentionally compresses two distinct branches to one endpoint result.
		{RetentionHighestConfidence, []int{0}, []int{2}},
	} {
		t.Run(string(test.policy), func(t *testing.T) {
			got, err := Retain(chains, test.policy)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("Retain() = %v, want %v", got, test.want)
			}
			var originals []int
			for _, index := range got {
				originals = append(originals, entries[index].Primary)
			}
			if !reflect.DeepEqual(originals, test.originals) {
				t.Fatalf("original input mapping = %v, want %v", originals, test.originals)
			}
		})
	}
	if got := RetainEntries(entryInputs); !reflect.DeepEqual(got, []EntrySelection{{Primary: 0}, {Primary: 1}}) {
		t.Fatalf("entry selection is not idempotent: %+v", got)
	}
	after, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("selection mutated inputs: got %s, want %s", after, before)
	}
}
