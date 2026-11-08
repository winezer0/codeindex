package sarif

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testSarifJSON = `{
  "version": "2.1.0",
  "$schema": "https://schemastore.azurewebsites.net/schemas/json/sarif-2.1.0.json",
  "runs": [
    {
      "tool": {
        "driver": {
          "name": "TestScanner",
          "version": "1.0",
          "rules": [
            {"id": "SQLI001"}
          ]
        }
      },
      "results": [
        {
          "ruleId": "SQLI001",
          "level": "error",
          "message": {"text": "SQL injection in query builder"},
          "locations": [
            {
              "physicalLocation": {
                "artifactLocation": {"uri": "src/db/query.go"},
                "region": {"startLine": 42, "endLine": 45}
              }
            }
          ]
        }
      ]
    }
  ]
}`

// TestParseSarifJSON tests parsing a standard SARIF v2.1.0 JSON.
func TestParseSarifJSON(t *testing.T) {
	vulns, err := ParseSarifJSON([]byte(testSarifJSON))
	if err != nil {
		t.Fatalf("ParseSarifJSON failed: %v", err)
	}
	if len(vulns) != 1 {
		t.Fatalf("expected 1 vuln, got %d", len(vulns))
	}
	v := vulns[0]
	if v.RuleID != "SQLI001" {
		t.Errorf("expected RuleID=SQLI001, got %s", v.RuleID)
	}
	if v.Message != "SQL injection in query builder" {
		t.Errorf("unexpected message: %s", v.Message)
	}
	if v.Severity != "high" {
		t.Errorf("expected severity=high for error level, got %s", v.Severity)
	}
	if v.FilePath != "src/db/query.go" {
		t.Errorf("expected file src/db/query.go, got %s", v.FilePath)
	}
	if v.StartLine != 42 {
		t.Errorf("expected startLine=42, got %d", v.StartLine)
	}
	if v.EndLine != 45 {
		t.Errorf("expected endLine=45, got %d", v.EndLine)
	}
}

// TestParseSarifJSON_EmptyRuns tests empty runs.
func TestParseSarifJSON_EmptyRuns(t *testing.T) {
	_, err := ParseSarifJSON([]byte(`{"version":"2.1.0","runs":[]}`))
	if err == nil {
		t.Fatal("expected error for empty runs")
	}
}

// TestParseSarifJSON_NoVersion tests missing version field.
func TestParseSarifJSON_NoVersion(t *testing.T) {
	_, err := ParseSarifJSON([]byte(`{"runs":[{"tool":{"driver":{"name":"T"}},"results":[]}]}`))
	if err == nil {
		t.Fatal("expected error for missing version")
	}
}

// TestParseSarifJSON_InvalidJSON tests invalid JSON input.
func TestParseSarifJSON_InvalidJSON(t *testing.T) {
	_, err := ParseSarifJSON([]byte(`not json`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// TestParseSarifJSON_LevelMapping tests severity level mapping.
func TestParseSarifJSON_LevelMapping(t *testing.T) {
	cases := []struct {
		level    string
		expected string
	}{
		{"error", "high"},
		{"warning", "medium"},
		{"note", "low"},
		{"none", "info"},
		{"", "info"},
	}
	for _, c := range cases {
		data := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"}},"results":[{"ruleId":"R","level":"` +
			c.level + `","message":{"text":"msg"}}]}]}`
		vulns, err := ParseSarifJSON([]byte(data))
		if err != nil {
			t.Fatalf("level=%s: %v", c.level, err)
		}
		if len(vulns) != 1 || vulns[0].Severity != c.expected {
			t.Errorf("level=%s: expected severity=%s, got %s", c.level, c.expected, vulns[0].Severity)
		}
	}
}

// TestParseSarifJSON_MultipleResults tests multiple results.
func TestParseSarifJSON_MultipleResults(t *testing.T) {
	data := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"}},"results":[
		{"ruleId":"R1","level":"error","message":{"text":"m1"}},
		{"ruleId":"R2","level":"warning","message":{"text":"m2"}}
	]}]}`
	vulns, err := ParseSarifJSON([]byte(data))
	if err != nil {
		t.Fatalf("ParseSarifJSON failed: %v", err)
	}
	if len(vulns) != 2 {
		t.Fatalf("expected 2 vulns, got %d", len(vulns))
	}
	if vulns[0].RuleID != "R1" || vulns[1].RuleID != "R2" {
		t.Errorf("unexpected rule IDs: %s, %s", vulns[0].RuleID, vulns[1].RuleID)
	}
}

// TestParseSarifFile_NotFound tests a nonexistent file.
func TestParseSarifFile_NotFound(t *testing.T) {
	_, err := ParseSarifFile("/nonexistent/file.sarif")
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
	if !strings.Contains(err.Error(), "sarif: read") {
		t.Errorf("expected sarif read error, got: %v", err)
	}
}

// TestParseSarifFile_Valid tests parsing a valid SARIF file by path.
func TestParseSarifFile_Valid(t *testing.T) {
	dir, _ := os.MkdirTemp("", "sarif_test_*")
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "test.sarif")
	os.WriteFile(path, []byte(testSarifJSON), 0644)

	vulns, err := ParseSarifFile(path)
	if err != nil {
		t.Fatalf("ParseSarifFile failed: %v", err)
	}
	if len(vulns) != 1 {
		t.Fatalf("expected 1 vuln, got %d", len(vulns))
	}
}

// TestParseSarifJSON_NoLocations tests a result without locations.
func TestParseSarifJSON_NoLocations(t *testing.T) {
	data := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"}},"results":[{"ruleId":"R1","level":"error","message":{"text":"no loc"}}]}]}`
	vulns, err := ParseSarifJSON([]byte(data))
	if err != nil {
		t.Fatalf("ParseSarifJSON failed: %v", err)
	}
	if len(vulns) != 1 {
		t.Fatalf("expected 1 vuln, got %d", len(vulns))
	}
	if vulns[0].FilePath != "" {
		t.Errorf("expected empty file path, got %s", vulns[0].FilePath)
	}
	if vulns[0].StartLine != 0 {
		t.Errorf("expected 0 startLine, got %d", vulns[0].StartLine)
	}
}

// TestParseSarifJSON_MultipleRuns tests multiple runs.
func TestParseSarifJSON_MultipleRuns(t *testing.T) {
	data := `{"version":"2.1.0","runs":[
		{"tool":{"driver":{"name":"T1"}},"results":[{"ruleId":"R1","level":"error","message":{"text":"m1"}}]},
		{"tool":{"driver":{"name":"T2"}},"results":[{"ruleId":"R2","level":"warning","message":{"text":"m2"}}]}
	]}`
	vulns, err := ParseSarifJSON([]byte(data))
	if err != nil {
		t.Fatalf("ParseSarifJSON failed: %v", err)
	}
	if len(vulns) != 2 {
		t.Fatalf("expected 2 vulns, got %d", len(vulns))
	}
	if vulns[0].RuleID != "R1" || vulns[1].RuleID != "R2" {
		t.Errorf("unexpected rule IDs: %s, %s", vulns[0].RuleID, vulns[1].RuleID)
	}
}

// TestParseSarifJSON_UnknownLevel tests an unknown level value.
func TestParseSarifJSON_UnknownLevel(t *testing.T) {
	data := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"}},"results":[{"ruleId":"R","level":"unknown","message":{"text":"m"}}]}]}`
	vulns, err := ParseSarifJSON([]byte(data))
	if err != nil {
		t.Fatalf("ParseSarifJSON failed: %v", err)
	}
	if vulns[0].Severity != "info" {
		t.Errorf("expected severity info for unknown level, got %s", vulns[0].Severity)
	}
}

// TestMapLevel tests MapLevel full coverage.
func TestMapLevel(t *testing.T) {
	tests := []struct{ input, want string }{
		{"error", "high"},
		{"warning", "medium"},
		{"note", "low"},
		{"none", "info"},
		{"", "info"},
		{"ERROR", "info"},
		{"Warning", "info"},
	}
	for _, tt := range tests {
		if got := MapLevel(tt.input); got != tt.want {
			t.Errorf("MapLevel(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// TestParseSarifJSON_ZeroEndLine tests the scenario where endLine is 0.
func TestParseSarifJSON_ZeroEndLine(t *testing.T) {
	data := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"}},"results":[{"ruleId":"R1","level":"error","message":{"text":"m"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"/a.go"},"region":{"startLine":5}}}]}]}]}`
	vulns, err := ParseSarifJSON([]byte(data))
	if err != nil {
		t.Fatalf("ParseSarifJSON failed: %v", err)
	}
	if len(vulns) != 1 {
		t.Fatalf("expected 1 vuln, got %d", len(vulns))
	}
	if vulns[0].EndLine != 0 {
		t.Errorf("expected 0 endLine (omitted), got %d", vulns[0].EndLine)
	}
}

// TestParseSarifJSON_NilVulns tests returning an empty slice instead of nil when no results.
func TestParseSarifJSON_NilVulns(t *testing.T) {
	data := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"}},"results":[]}]}`
	vulns, err := ParseSarifJSON([]byte(data))
	if err != nil {
		t.Fatalf("ParseSarifJSON failed: %v", err)
	}
	if vulns == nil {
		t.Error("expected non-nil slice for empty results")
	}
	if len(vulns) != 0 {
		t.Errorf("expected 0 vulns, got %d", len(vulns))
	}
}
