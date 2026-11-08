package rulecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestFixtureSources verifies explicit ownership, containment and failures.
func TestFixtureSources(t *testing.T) {
	for _, test := range []struct {
		name  string
		file  rule.RuleTestFile
		valid bool
	}{
		{"inline", rule.RuleTestFile{Content: "inline"}, true},
		{"conflict", rule.RuleTestFile{Content: "inline", Fixture: "vulndemo/a.go"}, false},
		{"escape", rule.RuleTestFile{Fixture: "vulndemo/../config.yaml"}, false},
		{"outside root", rule.RuleTestFile{Fixture: "config.yaml"}, false},
		{"absolute", rule.RuleTestFile{Fixture: filepath.Join(t.TempDir(), "a.go")}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := FixtureSource(test.file)
			if test.valid {
				if err != nil || string(got) != "inline" {
					t.Fatalf("source=%q error=%v", got, err)
				}
				return
			}
			if err == nil {
				t.Fatal("invalid source accepted")
			}
		})
	}
	workspace := t.TempDir()
	root := filepath.Join(workspace, rule.SharedFixtureRoot)
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "unit.go")
	if err := os.WriteFile(target, []byte("shared"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := sharedFixtureSource(filepath.Join(workspace, "nested"), "vulndemo/unit.go")
	if err != nil || string(got) != "shared" {
		t.Fatalf("source=%q error=%v", got, err)
	}
	if _, err := sharedFixtureSource(workspace, "vulndemo/missing.go"); err == nil {
		t.Fatal("missing file accepted")
	}
	outside := filepath.Join(workspace, "outside.go")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSharedFixture(root, outside); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("escape error=%v", err)
	}
	if _, err := readSharedFixture(filepath.Join(workspace, "missing"), target); err == nil {
		t.Fatal("missing root accepted")
	}
	if _, err := readSharedFixture(root, root); err == nil {
		t.Fatal("directory accepted as source")
	}
	large, err := os.OpenFile(target, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := large.Truncate(maxFixtureBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := large.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := readSharedFixture(root, target); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("size error=%v", err)
	}
	if _, err := sharedFixtureSource(filepath.VolumeName(workspace)+string(filepath.Separator), "vulndemo/missing.go"); err == nil {
		t.Fatal("missing repository root accepted")
	}
}
