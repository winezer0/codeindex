package codematch

import (
	"context"
	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"os"
	"path/filepath"
	"testing"
)

// TestConfigSuffixScanSafety verifies binary exclusion and truncation reporting.
func TestConfigSuffixScanSafety(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string][]byte{
		"a.env":      []byte("PASSWORD=fictional_alpha_21\n"),
		"b.env":      []byte("PASSWORD=fictional_beta_32\n"),
		"binary.env": {0, 'P', 'A', 'S', 'S', 'W', 'O', 'R', 'D', '='},
		"ignore.txt": []byte("PASSWORD=fictional_ignored_43\n"),
	} {
		if err := os.WriteFile(filepath.Join(root, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	current := &rule.Rule{Description: "Fixture audit guidance", ConfirmationKind: "data", Name: "config", Mode: rule.ModeNone, Locate: rule.LocateCode,
		Suffixes: []string{".env"}, Sinks: []string{"PASSWORD="}}
	full := Execute(context.Background(), Request{Root: root, Rules: []*rule.Rule{current}})
	if full.Errors[0] != nil || len(full.Matches[0]) != 2 || full.ScannedFiles[0] != 2 {
		t.Fatalf("full scan = %#v", full)
	}
	unrestricted := *current
	unrestricted.Suffixes = nil
	allText := Execute(context.Background(), Request{Root: root, Rules: []*rule.Rule{&unrestricted}})
	if allText.Errors[0] != nil || len(allText.Matches[0]) != 3 {
		t.Fatalf("unrestricted scan = %#v", allText)
	}
	limited := Execute(context.Background(), Request{Root: root, Rules: []*rule.Rule{current}, Budget: textsearch.Budget{MaxFiles: 1}})
	if limited.Errors[0] == nil || !limited.Diagnostics.Truncated {
		t.Fatalf("limited scan = %#v", limited)
	}
}

// TestTextSuffixUnion scans language and explicit suffixes once each.
func TestTextSuffixUnion(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"main.go", "local.env", "ignore.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("match\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	current := &rule.Rule{Description: "Fixture audit guidance", ConfirmationKind: "data", Name: "union", Mode: rule.ModeNone, Locate: rule.LocateCode,
		Languages: []string{"go"}, Suffixes: []string{".ENV", ".env"}, Sinks: []string{"match"}}
	result := Execute(context.Background(), Request{Root: root, Rules: []*rule.Rule{current}})
	if result.Errors[0] != nil || len(result.Matches[0]) != 2 || result.ScannedFiles[0] != 2 {
		t.Fatalf("union scan = %#v", result)
	}
}
