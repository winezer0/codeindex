package codematch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// codeSource creates an isolated text-search input with deterministic content.
func codeSource(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestExecuteMatches verifies complete evidence, endpoint identity, and shared accounting.
func TestExecuteMatches(t *testing.T) {
	root := codeSource(t, "input\noutput\n")
	current := &rule.Rule{Name: "pair", Mode: rule.ModeCF, Locate: rule.LocateCode,
		Sources: []string{"input"}, Sinks: []string{"output"}, Languages: []string{"go"}}
	result := Execute(context.Background(), Request{Root: root, Rules: []*rule.Rule{current, {Name: "same", Sinks: []string{"output"}}}})
	expected := [][]Match{{
		{Text: textsearch.Match{PatternID: "00000000:00000000", FilePath: "main.go", StartByte: 0, EndByte: 5, StartLine: 1, EndLine: 1, StartColumn: 1, EndColumn: 6, MatchedText: "input", ContextText: "input"}, Pattern: "input", Role: rule.EndpointSource},
		{Text: textsearch.Match{PatternID: "00000000:00000001", FilePath: "main.go", StartByte: 6, EndByte: 12, StartLine: 2, EndLine: 2, StartColumn: 1, EndColumn: 7, MatchedText: "output", ContextText: "output"}, Pattern: "output", Role: rule.EndpointSink},
	}, {{Text: textsearch.Match{PatternID: "00000001:00000000", FilePath: "main.go", StartByte: 6, EndByte: 12, StartLine: 2, EndLine: 2, StartColumn: 1, EndColumn: 7, MatchedText: "output", ContextText: "output"}, Pattern: "output", Role: rule.EndpointSink}}}
	if !reflect.DeepEqual(result.Matches, expected) || !reflect.DeepEqual(result.Errors, []error{nil, nil}) {
		t.Fatalf("matches = %#v; errors = %v", result.Matches, result.Errors)
	}
	expectedDiagnostics := textsearch.Diagnostics{ScannedFiles: 1, ScannedBytes: 13, PatternChecks: 3,
		PatternScannedFiles: map[string]int{"00000000:00000000": 1, "00000000:00000001": 1, "00000001:00000000": 1}}
	if !reflect.DeepEqual(result.Diagnostics, expectedDiagnostics) || !reflect.DeepEqual(result.ScannedFiles, []int{1, 1}) {
		t.Fatalf("accounting = %#v, %v", result.Diagnostics, result.ScannedFiles)
	}
}

// TestExecuteValidation isolates malformed rules and validates empty frozen inventories.
func TestExecuteValidation(t *testing.T) {
	root := codeSource(t, "hit\n")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, test := range []struct {
		name    string
		ctx     context.Context
		request Request
		errors  []string
	}{
		{name: "nil_context", request: Request{Rules: []*rule.Rule{{}}}, errors: []string{contextRequired}},
		{name: "cancelled", ctx: cancelled, request: Request{Rules: []*rule.Rule{{}}}, errors: []string{context.Canceled.Error()}},
		{name: "no_rules", ctx: context.Background(), request: Request{Root: root}, errors: []string{}},
		{name: "empty_frozen", ctx: context.Background(), request: Request{Root: root, Frozen: true, Rules: []*rule.Rule{{Sinks: []string{"hit"}}}}, errors: []string{""}},
		{name: "frozen_invalid", ctx: context.Background(), request: Request{Root: root, Frozen: true, Rules: []*rule.Rule{nil, {Suffixes: []string{"go"}}, {Sinks: []string{"hit", "["}}}}, errors: []string{ruleRequired, `rule: invalid suffixes value "go"`, "CODE pattern \"[\": error parsing regexp: missing closing ]: `[`"}},
		{name: "invalid_isolated", ctx: context.Background(), request: Request{Root: root, Rules: []*rule.Rule{nil, {Sinks: []string{"["}}, {Sinks: []string{"hit"}}}}, errors: []string{ruleRequired, "CODE pattern \"[\": error parsing regexp: missing closing ]: `[`", ""}},
		{name: "no_patterns", ctx: context.Background(), request: Request{Root: root, Rules: []*rule.Rule{{}}}, errors: []string{""}},
		{name: "no_root", ctx: context.Background(), request: Request{Rules: []*rule.Rule{{Sinks: []string{"hit"}}}}, errors: []string{"textsearch: root and patterns are required"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := Execute(test.ctx, test.request)
			messages := make([]string, len(result.Errors))
			for index, err := range result.Errors {
				if err != nil {
					messages[index] = err.Error()
				}
			}
			if !reflect.DeepEqual(messages, test.errors) {
				t.Fatalf("errors = %q; want %q", messages, test.errors)
			}
			if test.name == "invalid_isolated" && len(result.Matches[2]) != 1 {
				t.Fatalf("valid rule lost matches: %#v", result.Matches)
			}
			if test.request.Frozen && (result.Diagnostics.ScannedFiles != 0 || !reflect.DeepEqual(result.ScannedFiles, make([]int, len(test.request.Rules)))) {
				t.Fatalf("empty frozen inventory was scanned: %#v", result)
			}
		})
	}
}

// TestExecuteIncomplete retains matches and structured diagnostics for limited work.
func TestExecuteIncomplete(t *testing.T) {
	root := codeSource(t, "a\na\nb\nb\n")
	for _, test := range []struct {
		name    string
		request Request
		code    string
	}{
		{name: "pattern_limit", request: Request{Budget: textsearch.Budget{MaxMatchesPerPattern: 1}}, code: textsearch.IssueMatchLimit},
		{name: "file_limit", request: Request{Budget: textsearch.Budget{MaxFileBytes: 1}}, code: textsearch.IssueFileTooLarge},
		{name: "total_bytes", request: Request{Budget: textsearch.Budget{MaxTotalBytes: 1}}, code: IssueBudget},
		{name: "missing", request: Request{Frozen: true, Files: []plan.PlannedFile{{Path: "missing.go"}}}, code: textsearch.IssueReadFailed},
		{name: "changed", request: Request{Frozen: true, Files: []plan.PlannedFile{{Path: "main.go", ContentDigest: "old"}}}, code: textsearch.IssueSourceChanged},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.request.Root = root
			test.request.Rules = []*rule.Rule{{Sinks: []string{"a", "b"}}}
			result := Execute(context.Background(), test.request)
			var incomplete *IncompleteScanError
			if !errors.As(result.Errors[0], &incomplete) || incomplete.Error() != "codematch: incomplete scan (1 issue(s))" {
				t.Fatalf("error = %#v", result.Errors[0])
			}
			if len(incomplete.Issues) != 1 || incomplete.Issues[0].Code != test.code {
				t.Fatalf("issues = %#v", incomplete.Issues)
			}
			if test.name == "pattern_limit" && (!reflect.DeepEqual(incomplete.Issues[0].Patterns, []string{"a", "b"}) || len(result.Matches[0]) != 2) {
				t.Fatalf("partial evidence = %#v; issues = %#v", result.Matches, incomplete.Issues)
			}
		})
	}
}
