package codematch

import (
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestIssueRouting verifies exact issue ownership, deduplication, and failure preservation.
func TestIssueRouting(t *testing.T) {
	owners := map[string]patternOwner{
		"a": {ruleIndex: 0, expression: "same"}, "b": {ruleIndex: 0, expression: "same"},
		"c": {ruleIndex: 1, expression: "other"},
	}
	for _, test := range []struct {
		name     string
		issue    textsearch.Issue
		expected map[int][]string
	}{
		{name: "global", expected: map[int][]string{0: nil, 1: nil}},
		{name: "owned", issue: textsearch.Issue{PatternIDs: []string{"a", "b", "missing", "c"}}, expected: map[int][]string{0: {"same"}, 1: {"other"}}},
		{name: "unknown", issue: textsearch.Issue{PatternIDs: []string{"missing"}}, expected: map[int][]string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if actual := affectedRules(test.issue, owners); !reflect.DeepEqual(actual, test.expected) {
				t.Fatalf("affected = %#v; want %#v", actual, test.expected)
			}
		})
	}
	previous := errors.New("invalid rule")
	result := Result{Errors: []error{nil, previous}}
	assignIssues(&result, textsearch.Diagnostics{Reasons: []string{textsearch.ReasonMaxFiles}, Issues: []textsearch.Issue{{Code: "test", Reason: "partial"}}}, owners)
	var incomplete *IncompleteScanError
	if !errors.As(result.Errors[0], &incomplete) || result.Errors[1] != previous {
		t.Fatalf("errors = %v", result.Errors)
	}
	expected := []IncompleteIssue{{Code: "test", Reason: "partial"}, {Code: IssueBudget, Reason: budgetTruncated}}
	if !reflect.DeepEqual(incomplete.Issues, expected) {
		t.Fatalf("issues = %#v; want %#v", incomplete.Issues, expected)
	}
	setUnsetErrors(&result, errors.New("later"))
	if result.Errors[0] != incomplete || result.Errors[1] != previous {
		t.Fatalf("previous errors replaced: %v", result.Errors)
	}
}

// TestSharedBudgetReasons keeps per-pattern limits separate from global limits.
func TestSharedBudgetReasons(t *testing.T) {
	for _, test := range []struct {
		reason   string
		expected bool
	}{
		{textsearch.ReasonMaxFiles, true}, {textsearch.ReasonMaxTotalBytes, true},
		{textsearch.ReasonMaxMatches, true}, {textsearch.ReasonMaxPatternChecks, true},
		{textsearch.ReasonMaxMatchesPerPattern, false}, {textsearch.ReasonMaxMatchesPerFile, false}, {"unknown", false},
	} {
		t.Run(test.reason, func(t *testing.T) {
			if actual := hasGlobalTruncation([]string{test.reason}); actual != test.expected {
				t.Fatalf("global = %v; want %v", actual, test.expected)
			}
		})
	}
}

// TestSearchBudget verifies defaults and every caller-configurable bound.
func TestSearchBudget(t *testing.T) {
	expected := textsearch.Budget{MaxFiles: 1_000_000, MaxFileBytes: 1 << 20, MaxMatches: 2000,
		MaxMatchesPerFile: 2000, MaxMatchesPerPattern: 1000, Workers: 1, QueueSize: 16}
	if actual := searchBudget(textsearch.Budget{}, 2); actual != expected {
		t.Fatalf("defaults = %#v; want %#v", actual, expected)
	}
	configured := textsearch.Budget{MaxFiles: 2, MaxFileBytes: 3, MaxTotalBytes: 4, MaxMatches: 5,
		MaxMatchesPerFile: 6, MaxMatchesPerPattern: 7, MaxPatternChecks: 8, Workers: 9, QueueSize: 10}
	if actual := searchBudget(configured, 2); actual != configured {
		t.Fatalf("configured = %#v; want %#v", actual, configured)
	}
	entries := patternEntries(&rule.Rule{Mode: rule.ModeCF, Sources: []string{"graph_source"}, Sinks: []string{"sink"}})
	if !reflect.DeepEqual(entries, []patternOwner{{expression: "sink", role: rule.EndpointSink}}) {
		t.Fatalf("graph expressions = %#v", entries)
	}
}
