package rule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRule_GetMode_SinkOnlyCF(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call",
		Name:     "test-single",
		Sources:  nil,
		Sinks:    []string{"crypto/md5.*"},
		MaxDepth: 0,
	}
	if mode := r.GetMode(); mode != ModeCF {
		t.Errorf("期望 ModeCF，得到 %s", mode)
	}
}

func TestRule_GetMode_CallFlow(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call",
		Name:     "test-callflow",
		Sources:  []string{"net/http.*HandleFunc"},
		Sinks:    []string{"os/exec.Command"},
		MaxDepth: 10,
	}
	if mode := r.GetMode(); mode != ModeCF {
		t.Errorf("期望 ModeCF，得到 %s", mode)
	}
}

func TestRule_GetMode_Taint(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data",
		Name:     "test-taint",
		Mode:     ModeTF,
		Sources:  []string{"http.Request.FormValue"},
		Sinks:    []string{"os/exec.Command"},
		MaxDepth: 12,
	}
	if mode := r.GetMode(); mode != ModeTF {
		t.Errorf("期望 ModeTF，得到 %s", mode)
	}
}

func TestRule_GetMode_Invalid(t *testing.T) {
	cases := []struct {
		name string
		rule *Rule
	}{
		{"空源汇", &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "empty", Sources: nil, Sinks: nil}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if mode := c.rule.GetMode(); mode != "" {
				t.Errorf("期望空 mode，得到 %s", mode)
			}
		})
	}
}

func TestRule_Validate_SinkOnlyCF(t *testing.T) {
	// valid sink-only match
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "valid", Severity: SeverityHigh, Category: CategoryCryptoMisuse, Sources: nil, Sinks: []string{"crypto/md5.*"}, MaxDepth: 0}
	if err := r.Validate(); err != nil {
		t.Errorf("合法规则不应返回错误: %v", err)
	}
}

func TestRule_Validate_CallFlow(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "cf-valid", Severity: SeverityHigh, Category: CategoryCommandInjection, Sources: []string{"a"}, Sinks: []string{"b"}, MaxDepth: 10}
	if err := r.Validate(); err != nil {
		t.Errorf("合法调用流规则不应返回错误: %v", err)
	}
	r2 := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "cf-empty-src", Severity: SeverityHigh, Category: CategoryCommandInjection, Mode: ModeCF, Sources: nil, Sinks: []string{"b"}, MaxDepth: 10}
	if err := r2.Validate(); err != nil {
		t.Errorf("CF sink-only rule should validate: %v", err)
	}
	r3 := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "cf-empty-sink", Severity: SeverityHigh, Category: CategoryCommandInjection, Mode: ModeCF, Sources: []string{"a"}, MaxDepth: 10}
	if err := r3.Validate(); err != nil {
		t.Errorf("CF source-only rule should validate: %v", err)
	}
}

func TestRule_Validate_Taint(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "taint-valid", Severity: SeverityHigh, Category: CategoryCommandInjection, Mode: ModeTF, Sources: []string{"a"}, Sinks: []string{"b"}, MaxDepth: 12}
	if err := r.Validate(); err != nil {
		t.Errorf("合法污点规则不应返回错误: %v", err)
	}
	r2 := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "taint-source", Severity: SeverityHigh, Category: CategoryCommandInjection, Mode: ModeTF, Sources: []string{"a"}, MaxDepth: 12}
	if err := r2.Validate(); err != nil {
		t.Errorf("TF source-only rule should validate: %v", err)
	}
	r3 := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "taint-sink", Severity: SeverityHigh, Category: CategoryCommandInjection, Mode: ModeTF, Sinks: []string{"b"}, MaxDepth: 12}
	if err := r3.Validate(); err != nil {
		t.Errorf("TF sink-only rule should validate: %v", err)
	}
}

func TestRuleValidateTaintUsesExistingEndpoints(t *testing.T) {
	r := &Rule{Locate: "NODE", ConfirmationKind: "data",
		Name: "taint-slot", Description: "test", Severity: SeverityHigh, Category: CategoryCommandInjection,
		Mode: ModeTF, Sources: []string{"Source"}, Sinks: []string{"os/exec.Command"},
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestRule_Validate_Unknown(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "unknown", Sources: nil, Sinks: nil}
	if err := r.Validate(); err == nil {
		t.Error("unknown mode should error")
	}
}

func TestRuleSet_Count_Empty(t *testing.T) {
	rs := &RuleSet{}
	if rs.Count() != 0 {
		t.Errorf("empty rule set Count should be 0, got %d", rs.Count())
	}
}

func TestLoader_Load_NonExistentPath(t *testing.T) {
	loader := NewLoader("testdata/nonexistent")
	_, err := loader.Load()
	if err == nil {
		t.Fatal("不存在的路径应返回错误")
	}
}

func TestLoader_LoadTolerant_SkipsInvalidRule(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.yaml")
	data := `rules:
    - name: valid-sink-reverse
      match: call
      confirmation_kind: data
      severity: high
      category: command_injection
      sources: []
      sinks: ["Command"]
      description: Fixture audit guidance
      locate: NODE
    - name: invalid-empty-sink-cf
      match: call
      confirmation_kind: data
      severity: high
      category: command_injection
      sources: []
      sinks: []
      description: Fixture audit guidance
      locate: NODE
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write rule fixture: %v", err)
	}

	loader := NewLoader(path)
	rules, issues, err := loader.LoadTolerant()
	if err != nil {
		t.Fatalf("LoadTolerant error: %v", err)
	}
	if rules.Count() != 1 {
		t.Fatalf("expected 1 valid rule, got %d", rules.Count())
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue, got %d", len(issues))
	}
	if issues[0].RuleName != "invalid-empty-sink-cf" {
		t.Fatalf("unexpected issue rule: %s", issues[0].RuleName)
	}
	if !strings.Contains(issues[0].Error(), "sources or sinks must not be empty") {
		t.Fatalf("unexpected issue error: %s", issues[0].Error())
	}
}

// TestLoaderLoadTolerantDirectory traverses nested rule files and skips invalid rules.
func TestLoaderLoadTolerantDirectory(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(root, "ignored.txt"):  "not YAML",
		filepath.Join(root, "invalid.yaml"): "rules:\n    - name: invalid\n      match: direct\n      confirmation_kind: data\n      locate: CODE\n      severity: high\n      category: sensitive_data_leak\n      description: Fixture audit guidance\n",
		filepath.Join(nested, "valid.yml"):  "rules:\n    - name: valid\n      match: direct\n      confirmation_kind: data\n      locate: CODE\n      severity: high\n      category: sensitive_data_leak\n      sinks: ['secret']\n      description: Fixture audit guidance\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	loaded, issues, err := NewLoader(root, root).LoadTolerant()
	if err != nil || loaded.Count() != 1 || len(issues) != 1 || loaded.Rules[0].Name != "valid" {
		t.Fatalf("tolerant directory = %#v, %#v, %v", loaded, issues, err)
	}
}

func TestRuleSet_Count(t *testing.T) {
	rs := &RuleSet{}
	if rs.Count() != 0 {
		t.Errorf("empty rule set Count should be 0, got %d", rs.Count())
	}
	rs.Rules = append(rs.Rules, Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "r1"})
	rs.Rules = append(rs.Rules, Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "r2"})
	rs.Rules = append(rs.Rules, Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "r3"})
	if rs.Count() != 3 {
		t.Errorf("期望 Count=3，得到 %d", rs.Count())
	}
}

func TestRule_MixedRules(t *testing.T) {
	rules := []Rule{
		{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "单点匹配", Sources: nil, Sinks: []string{"md5.*"}, MaxDepth: 0},
		{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "调用流", Sources: []string{"a"}, Sinks: []string{"b"}, MaxDepth: 10},
		{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "污点", Mode: ModeTF, Sources: []string{"c"}, Sinks: []string{"d"}, MaxDepth: 12},
	}
	expected := []RuleMode{ModeCF, ModeCF, ModeTF}
	for i, r := range rules {
		if mode := r.GetMode(); mode != expected[i] {
			t.Errorf("规则 %q: 期望 mode=%s，得到 %s", r.Name, expected[i], mode)
		}
	}
}

func TestSeverityRank(t *testing.T) {
	tests := []struct {
		severity Severity
		rank     int
		valid    bool
	}{
		{severity: SeverityCritical, rank: 0, valid: true},
		{severity: SeverityHigh, rank: 1, valid: true},
		{severity: SeverityMedium, rank: 2, valid: true},
		{severity: SeverityLow, rank: 3, valid: true},
		{severity: SeverityInfo, rank: 4, valid: true},
		{severity: Severity("unknown"), valid: false},
	}
	for _, test := range tests {
		rank, valid := SeverityRank(test.severity)
		if rank != test.rank || valid != test.valid {
			t.Errorf("SeverityRank(%q) = %d, %t", test.severity, rank, valid)
		}
	}
}

func TestRuleModes(t *testing.T) {
	if ModeCF != "call" {
		t.Errorf("期望 ModeCF=CF，得到 %s", ModeCF)
	}
	if ModeTF != "taint" {
		t.Errorf("expected ModeTF=TF, got %s", ModeTF)
	}
}

func TestRule_Validate_RemovesLongModeAliases(t *testing.T) {
	cases := []struct {
		name string
		mode RuleMode
	}{
		{name: "call_flow alias removed", mode: RuleMode("call_flow")},
		{name: "taint alias removed", mode: RuleMode("taint")},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: c.name, Mode: c.mode, Sources: []string{"a"}, Sinks: []string{"b"}}
			if err := r.Validate(); err == nil {
				t.Fatalf("expected removed mode alias %q to be invalid", c.mode)
			}
		})
	}
}

func TestCategories(t *testing.T) {
	if CategoryCommandInjection != "command_injection" {
		t.Errorf("期望 CategoryCommandInjection=command_injection，得到 %s", CategoryCommandInjection)
	}
	if CategorySQLInjection != "sql_injection" {
		t.Errorf("期望 CategorySQLInjection=sql_injection，得到 %s", CategorySQLInjection)
	}
	if CategoryXSS != "xss" {
		t.Errorf("期望 CategoryXSS=xss，得到 %s", CategoryXSS)
	}
	if CategoryPathTraversal != "path_traversal" {
		t.Errorf("期望 CategoryPathTraversal=path_traversal，得到 %s", CategoryPathTraversal)
	}
}

func TestRule_GetMode_SinkOnlyCFExactConditions(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "exact-single", Sources: nil, Sinks: []string{"a"}, MaxDepth: 0}
	if mode := r.GetMode(); mode != ModeCF {
		t.Errorf("期望 ModeCF，得到 %s", mode)
	}
}

func TestRule_Validate_SinkOnlyCFWithEmptySinks(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Name: "empty-sinks", Sources: nil, Sinks: nil, MaxDepth: 0}
	if err := r.Validate(); err == nil {
		t.Error("point mode with empty sinks should error")
	}
}

func TestRule_Validate_CallFlowWithEmptySources(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "cf-empty-src", Severity: SeverityHigh, Category: CategoryCommandInjection, Mode: ModeCF, Sources: nil, Sinks: []string{"b"}, MaxDepth: 10}
	if err := r.Validate(); err != nil {
		t.Errorf("CF sink-only rule should validate: %v", err)
	}
}

func TestRule_Validate_TaintWithEmptySinks(t *testing.T) {
	r := &Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "taint-empty-sink", Severity: SeverityHigh, Category: CategoryCommandInjection, Mode: ModeTF, Sources: []string{"a"}, Sinks: nil, MaxDepth: 12}
	if err := r.Validate(); err != nil {
		t.Errorf("TF source-only rule should validate: %v", err)
	}
}
