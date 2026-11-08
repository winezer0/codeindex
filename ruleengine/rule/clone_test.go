package rule

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestRuleSetClone preserves full definitions and isolates every nested mutable field.
func TestRuleSetClone(t *testing.T) {
	input := &RuleSet{Rules: []Rule{{
		Name: "original", Languages: []string{"go"}, Suffixes: []string{".go"},
		Sources: []string{"Source"}, Sinks: []string{"Sink"}, Sanitizers: []string{"Clean"}, Gadgets: []string{"Proxy"},
		SourceFilters: &EndpointFilters{Kinds: []string{"function"}, Packages: []string{"source/package"}},
		SinkFilters:   &EndpointFilters{Kinds: []string{"method"}, Packages: []string{"sink/package"}},
		EdgeFilters:   &EdgeFilters{Kinds: []string{"calls"}, Origins: []string{"origin"}},
		TestCases:     []RuleTestCase{{Name: "case", Files: []RuleTestFile{{Path: "main.go", Content: "original"}}}},
	}}}
	want, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	clone := input.Clone()
	if !reflect.DeepEqual(clone, input) {
		t.Fatalf("clone changed the definition: got=%+v want=%+v", clone, input)
	}
	current := &clone.Rules[0]
	current.Name = "changed"
	for _, values := range [][]string{current.Languages, current.Suffixes, current.Sources, current.Sinks,
		current.Sanitizers, current.Gadgets, current.SourceFilters.Kinds, current.SourceFilters.Packages,
		current.SinkFilters.Kinds, current.SinkFilters.Packages, current.EdgeFilters.Kinds, current.EdgeFilters.Origins} {
		values[0] = "changed"
	}
	current.TestCases[0].Name = "changed"
	current.TestCases[0].Files[0].Content = "changed"
	got, err := json.Marshal(input)
	if err != nil || string(got) != string(want) {
		t.Fatalf("clone mutated its input: got=%s want=%s error=%v", got, want, err)
	}
	for _, empty := range []*RuleSet{nil, {}, {Rules: []Rule{}}, {Rules: []Rule{{}}}} {
		if got := empty.Clone(); !reflect.DeepEqual(got, empty) {
			t.Fatalf("empty clone = %#v, want %#v", got, empty)
		}
	}
}
