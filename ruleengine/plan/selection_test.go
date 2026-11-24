package plan

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestSelectionMatchesLegacySemantics checks union, compound suffixes and shared scopes.
func TestSelectionMatchesLegacySemantics(t *testing.T) {
	root := t.TempDir()
	paths := []string{"a.GO", "b.java", "c.BLADE.PHP", "d.php", ".env.production", "README"}
	targets := make([]Target, 0, len(paths))
	for _, path := range paths {
		writeTarget(t, root, path, "test")
		targets = append(targets, Target{Path: path})
	}
	for _, test := range []struct {
		name                      string
		languages, suffixes, want []string
	}{
		{"language", []string{"go"}, nil, []string{"a.GO"}},
		{"languages", []string{"go", "java"}, nil, []string{"a.GO", "b.java"}},
		{"union", []string{"go"}, []string{".blade.php"}, []string{"a.GO", "c.BLADE.PHP"}},
		{"compound", nil, []string{".BLADE.PHP", ".blade.php"}, []string{"c.BLADE.PHP"}},
		{"overlap", nil, []string{".php", ".blade.php"}, []string{"c.BLADE.PHP", "d.php"}},
		{"configuration", nil, []string{".env.production"}, []string{".env.production"}},
		{"all", nil, nil, []string{".env.production", "README", "a.GO", "b.java", "c.BLADE.PHP", "d.php"}},
		{"none", nil, []string{".rs"}, []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			current := regexRule("one", rule.ModeNone, test.languages, []string{"test"})
			current.Suffixes = test.suffixes
			other := current
			other.ID, other.Name = "two", "two"
			value, err := Build(Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{current, other}, Targets: targets})
			if err != nil {
				t.Fatal(err)
			}
			if err := value.Validate(); err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0)
			if len(value.Rules) > 0 {
				for _, file := range value.FilesForRule(value.Rules[0]) {
					got = append(got, file.Path)
				}
				if len(value.FileSets) != 1 || value.Rules[0].FileSet != value.Rules[1].FileSet {
					t.Fatal("identical scopes were not shared")
				}
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("paths = %v, want %v", got, test.want)
			}
			legacy := make([]string, 0)
			for _, file := range EligibleFiles(value.Files, &current) {
				legacy = append(legacy, file.Path)
			}
			if !reflect.DeepEqual(got, legacy) {
				t.Fatalf("legacy mismatch: %v != %v", got, legacy)
			}
		})
	}
}

// TestSelectionIdentityRejectsDrift checks excluded definitions, selectors and tampered frozen plans.
func TestSelectionIdentityRejectsDrift(t *testing.T) {
	root := t.TempDir()
	writeTarget(t, root, "a.go", "test")
	goRule := regexRule("go", rule.ModeNone, []string{"go"}, []string{"test"})
	java := regexRule("java", rule.ModeNone, []string{"java"}, []string{"test"})
	input := Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{goRule, java}, Targets: []Target{{Path: "a.go"}}}
	first, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	input.Rules[1].Sinks = []string{"changed"}
	second, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	if first.Digest == second.Digest || first.Selection.CandidateDigest == second.Selection.CandidateDigest {
		t.Fatal("excluded definition drift was ignored")
	}
	input.RuleIDs = []string{"go", "java"}
	third, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	if second.Selection.CandidateDigest == third.Selection.CandidateDigest {
		t.Fatal("caller selector was ignored")
	}
	for _, change := range []func(*ScanPlan){
		func(p *ScanPlan) { p.SchemaVersion = "scan-plan/v2" },
		func(p *ScanPlan) { p.Selection.PolicyVersion = "old" },
		func(p *ScanPlan) { p.Selection.CandidateCount++ },
		func(p *ScanPlan) { p.Rules = nil },
		func(p *ScanPlan) { p.Files[0].ContentDigest = "changed" },
		func(p *ScanPlan) { p.FileSets[0][0] = 99 },
	} {
		data, _ := json.Marshal(first)
		var value ScanPlan
		if err := json.Unmarshal(data, &value); err != nil {
			t.Fatal(err)
		}
		change(&value)
		if value.Validate() == nil {
			t.Fatal("mutated plan was accepted")
		}
	}
}

// TestCandidateSelectorPrecedesApplicability checks explicit selections cannot execute extra rules.
func TestCandidateSelectorPrecedesApplicability(t *testing.T) {
	root := t.TempDir()
	writeTarget(t, root, "a.go", "test")
	goRule := regexRule("go", rule.ModeNone, []string{"go"}, []string{"test"})
	java := regexRule("java", rule.ModeNone, []string{"java"}, []string{"test"})
	input := Input{SourceRoot: root, Modes: []rule.RuleMode{rule.ModeNone}, Rules: []rule.Rule{goRule, java}, Targets: []Target{{Path: "a.go"}}, RuleIDs: []string{"java"}}
	value, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(value.Rules) != 0 || value.Selection.CandidateCount != 1 || value.Selection.ExcludedCount != 1 {
		t.Fatalf("selection = %#v", value)
	}
	input.RuleIDs = []string{}
	if _, err := Build(input); err == nil {
		t.Fatal("empty selector was treated as all rules")
	}
	input.RuleIDs = []string{"missing"}
	if _, err := Build(input); err == nil {
		t.Fatal("unknown selector was accepted")
	}
}

// BenchmarkRuleSelection compares applicability selection and serialized plan volume at one percent applicability.
func BenchmarkRuleSelection(b *testing.B) {
	files := make([]PlannedFile, 1000)
	for i := range files {
		files[i] = PlannedFile{Path: fmt.Sprintf("src/f%d.go", i), ContentDigest: "content"}
	}
	candidates := make([]PlannedRule, 2000)
	for i := range candidates {
		suffix := ".java"
		if i%100 == 0 {
			suffix = ".go"
		}
		candidates[i] = PlannedRule{ID: fmt.Sprintf("rule-%04d", i), DefinitionDigest: "definition", TextSuffixes: []string{suffix}}
	}
	for _, indexed := range []bool{false, true} {
		b.Run(fmt.Sprintf("indexed=%v", indexed), func(b *testing.B) {
			b.ReportAllocs()
			var value ScanPlan
			for n := 0; n < b.N; n++ {
				value = ScanPlan{Files: files, Rules: candidates}
				if indexed {
					value.Rules, value.FileSets, value.Selection = selectRules(candidates, files, []rule.RuleMode{rule.ModeNone}, nil)
				} else {
					for _, current := range candidates {
						_ = EligibleFiles(files, &rule.Rule{Suffixes: current.TextSuffixes})
					}
				}
			}
			b.StopTimer()
			encoded, err := json.Marshal(value)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportMetric(float64(len(encoded)), "plan_bytes/op")
			b.ReportMetric(float64(len(value.Rules)+1), "task_logs/op")
		})
	}
}
