package plan

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestBuildAdmissionErrors verifies stable failures at portable plan boundaries.
func TestBuildAdmissionErrors(t *testing.T) {
	root := t.TempDir()
	writeTarget(t, root, "a.go", "package a\n")
	valid := regexRule("valid", rule.ModeNone, []string{"go"}, []string{"hit"})
	for _, test := range []struct {
		name     string
		input    Input
		expected string
	}{
		{name: "source_root", expected: "scan plan: source root is required"},
		{name: "no_modes", input: Input{SourceRoot: root}, expected: "scan plan: at least one mode is required"},
		{name: "unknown_mode", input: Input{SourceRoot: root, Modes: []rule.RuleMode{"unknown"}}, expected: `scan plan: unsupported mode "unknown"`},
		{name: "invalid_rule", input: Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{{Mode: rule.ModeNone}}}, expected: `scan plan: rule "": rule: name must not be empty`},
		{name: "duplicate_rule", input: Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{valid, valid}}, expected: `scan plan: duplicate rule id "valid"`},
		{name: "duplicate_target", input: Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{valid}, Targets: []Target{{Path: "a.go"}, {Path: "A.GO"}}}, expected: `scan plan: duplicate target path "A.GO"`},
		{name: "empty_target", input: Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{valid}, Targets: []Target{{}}}, expected: `scan plan: target path must be repository-relative: ""`},
	} {
		t.Run(test.name, func(t *testing.T) {
			value, err := Build(test.input)
			if value != nil || err == nil || err.Error() != test.expected {
				t.Fatalf("Build() = %#v, %v; want %q", value, err, test.expected)
			}
		})
	}
}

// TestRuleDigestDetachesAndNormalizesFilters preserves caller ownership and definition identity.
func TestRuleDigestDetachesAndNormalizesFilters(t *testing.T) {
	first := regexRule("flow", rule.ModeCF, []string{"go", "go"}, []string{"target", "target"})
	first.SourceFilters = &rule.EndpointFilters{Kinds: []string{"method", "function", "method"}, Packages: []string{"b", "a"}}
	first.SinkFilters = &rule.EndpointFilters{Kinds: []string{"method", "function"}, Packages: []string{"b", "a", "a"}}
	first.EdgeFilters = &rule.EdgeFilters{Kinds: []string{"calls", "calls"}, Origins: []string{"ast_resolved", "lsp_resolved"}}
	first.Sanitizers = []string{"z", "a", "z"}
	first.Gadgets = []string{"g", "g"}
	before := (&rule.RuleSet{Rules: []rule.Rule{first}}).Clone().Rules[0]
	second := first
	second.Languages = []string{"go"}
	second.Sinks = []string{"target"}
	second.SourceFilters = &rule.EndpointFilters{Kinds: []string{"function", "method"}, Packages: []string{"a", "b"}}
	second.SinkFilters = second.SourceFilters
	second.EdgeFilters = &rule.EdgeFilters{Kinds: []string{"calls"}, Origins: []string{"lsp_resolved", "ast_resolved"}}
	second.Sanitizers = []string{"a", "z"}
	second.Gadgets = []string{"g"}
	firstDigest, err := ruleDigest(first)
	if err != nil {
		t.Fatal(err)
	}
	secondDigest, err := ruleDigest(second)
	if err != nil {
		t.Fatal(err)
	}
	if firstDigest != secondDigest || !reflect.DeepEqual(first, before) {
		t.Fatalf("digests = %q, %q; original = %#v", firstDigest, secondDigest, first)
	}
	if actual := EligibleFiles([]PlannedFile{{Path: "a.go"}}, nil); actual != nil {
		t.Fatalf("invalid rule files = %#v", actual)
	}
}
