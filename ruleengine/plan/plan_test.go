package plan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestPlanConfirmationContractIdentity binds explicit confirmation requirements to frozen work.
func TestPlanConfirmationContractIdentity(t *testing.T) {
	root := t.TempDir()
	writeTarget(t, root, "settings.txt", "marker")
	current := regexRule("sample", rule.ModeNone, nil, []string{"marker"})
	input := Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{current}, Targets: []Target{{Path: "settings.txt"}}}
	first, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	input.Rules[0].ConfirmationKind = "secret"
	second, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	if first.SchemaVersion != "scan-plan/v4" || first.Digest == second.Digest || first.Rules[0].DefinitionDigest == second.Rules[0].DefinitionDigest {
		t.Fatalf("confirmation contract did not invalidate plan identity: %#v, %#v", first, second)
	}
	encoded, err := json.Marshal(second.Rules[0])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["confirmation_kind"]) != `"secret"` || fields["verify"] != nil {
		t.Fatalf("unexpected planned contract: %s", encoded)
	}
}

func TestBuild(t *testing.T) {
	root := t.TempDir()
	writeTarget(t, root, "a.go", "package a\n")
	writeTarget(t, root, "dir/b.go", "package b\n")
	rules := []rule.Rule{
		regexRule("z-rule", rule.ModeNone, []string{"go"}, []string{"z"}),
		regexRule("a-rule", rule.ModeNone, []string{"go"}, []string{"a"}),
	}
	tests := []struct {
		name    string
		input   Input
		wantID  []string
		wantErr bool
	}{
		{
			name: "normalizes unordered inputs",
			input: Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: rules,
				Targets: []Target{{Path: "dir\\b.go", Language: "Go"}, {Path: "a.go", Language: "go"}}},
			wantID: []string{"a-rule", "z-rule"},
		},
		{
			name: "rejects selected mode without rules",
			input: Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeTF}, Rules: rules,
				Targets: []Target{{Path: "a.go", Language: "go"}}},
			wantErr: true,
		},
		{
			name: "rejects target outside root",
			input: Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: rules,
				Targets: []Target{{Path: "../a.go", Language: "go"}}},
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Build(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatal("Build() error = nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			if got.SchemaVersion != SchemaVersion || got.Digest == "" {
				t.Fatalf("Build() plan = %#v", got)
			}
			for index, want := range test.wantID {
				if got.Rules[index].ID != want {
					t.Fatalf("rules = %#v, want id %q at %d", got.Rules, want, index)
				}
			}
			if got.Files[0].Path != "a.go" || got.Files[1].Path != "dir/b.go" {
				t.Fatalf("files = %#v", got.Files)
			}
		})
	}
}

func TestBuildDeterministicDigest(t *testing.T) {
	root := t.TempDir()
	writeTarget(t, root, "a.go", "package a\n")
	writeTarget(t, root, "b.go", "package b\n")
	ruleA := regexRule("a", rule.ModeNone, []string{"go", "go"}, []string{"b", "a"})
	ruleB := regexRule("b", rule.ModeNone, []string{"go"}, []string{"z"})
	first, err := Build(Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{ruleB, ruleA}, Targets: []Target{{Path: "b.go"}, {Path: "a.go"}}})
	if err != nil {
		t.Fatalf("first Build() error = %v", err)
	}
	second, err := Build(Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone, rule.ModeNone}, Rules: []rule.Rule{ruleA, ruleB}, Targets: []Target{{Path: "a.go"}, {Path: "b.go"}}})
	if err != nil {
		t.Fatalf("second Build() error = %v", err)
	}
	if first.Digest != second.Digest {
		t.Fatalf("digest = %q, want %q", first.Digest, second.Digest)
	}
}

func TestEligibleFiles(t *testing.T) {
	files := []PlannedFile{{Path: "z.go"}, {Path: "a.py"}, {Path: "b.go"}}
	tests := []struct {
		name      string
		languages []string
		want      []string
	}{
		{name: "empty language keeps all", want: []string{"z.go", "a.py", "b.go"}},
		{name: "go keeps sorted go files", languages: []string{"go"}, want: []string{"b.go", "z.go"}},
		{name: "python keeps python files", languages: []string{"python"}, want: []string{"a.py"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := EligibleFiles(files, &rule.Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Languages: test.languages})
			if len(got) != len(test.want) {
				t.Fatalf("EligibleFiles() = %#v, want %v", got, test.want)
			}
			for index, want := range test.want {
				if got[index].Path != want {
					t.Fatalf("EligibleFiles() = %#v, want %v", got, test.want)
				}
			}
		})
	}
}

// TestPlanFileSuffixDigest verifies that suffix spelling is canonical but scope affects identity.
func TestPlanFileSuffixDigest(t *testing.T) {
	root := t.TempDir()
	writeTarget(t, root, ".env.production", "PASSWORD=fake\n")
	base := regexRule("config", rule.ModeNone, nil, []string{"PASSWORD="})
	build := func(suffixes []string) *ScanPlan {
		t.Helper()
		current := base
		current.Suffixes = suffixes
		value, err := Build(Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{current}, Targets: []Target{{Path: ".env.production"}}})
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	first := build([]string{".ENV.PRODUCTION", ".env.production"})
	second := build([]string{".env.production"})
	other := build([]string{".env"})
	if first.Digest != second.Digest || first.Digest == other.Digest {
		t.Fatalf("suffix digests = %q, %q, %q", first.Digest, second.Digest, other.Digest)
	}
	matching := base
	matching.Suffixes = []string{".ENV.PRODUCTION"}
	if got := EligibleFiles(first.Files, &matching); len(got) != 1 {
		t.Fatalf("matching files = %v", got)
	}
	matching.Suffixes = []string{".env"}
	if got := EligibleFiles(first.Files, &matching); len(got) != 0 {
		t.Fatalf("nonmatching files = %v", got)
	}
}

func regexRule(name string, mode rule.RuleMode, languages, sinks []string) rule.Rule {
	locate := rule.LocateNode
	if mode == rule.ModeNone {
		locate = rule.LocateCode
	}
	return rule.Rule{Locate: locate, ConfirmationKind: "data", ID: name, Name: name, Description: "test", Severity: rule.SeverityHigh,
		Category: rule.CategoryCommandInjection, Mode: mode, Languages: languages, Sinks: sinks}
}

func writeTarget(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir target: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
}
