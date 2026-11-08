package sarif

import (
	"encoding/json"
	"testing"
)

type sarifTestLog struct {
	Version string `json:"version"`
	Runs    []struct {
		Tool struct {
			Driver struct {
				Name    string `json:"name"`
				Version string `json:"version"`
				Rules   []struct {
					ID string `json:"id"`
				} `json:"rules"`
			} `json:"driver"`
		} `json:"tool"`
		Results []struct {
			RuleID    string `json:"ruleId"`
			RuleIndex int    `json:"ruleIndex"`
			Level     string `json:"level"`
			Locations []any  `json:"locations"`
			CodeFlows []any  `json:"codeFlows"`
		} `json:"results"`
	} `json:"runs"`
}

// TestBuild verifies rule deduplication, locations, and code-flow rendering.
func TestBuild(t *testing.T) {
	findings := []Finding{
		{
			RuleID: "rule-a", Message: "first", Severity: "high", Category: "injection",
			Location: Location{FilePath: "main.go", StartLine: 2, EndLine: 3},
			CodeFlow: []FlowHop{
				{FilePath: "", StartLine: 1, EndLine: 1},
				{FilePath: "source.go", StartLine: 4, EndLine: 5},
			},
		},
		{RuleID: "rule-a", Message: "second", Severity: "low"},
	}
	output, err := Build(BuildConfig{ToolName: "scanner", ToolVersion: "1.2.3"}, findings)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var report sarifTestLog
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("unmarshal SARIF: %v", err)
	}
	if report.Version != "2.1.0" || len(report.Runs) != 1 {
		t.Fatalf("Build() report = %#v", report)
	}
	run := report.Runs[0]
	if run.Tool.Driver.Name != "scanner" || run.Tool.Driver.Version != "1.2.3" {
		t.Fatalf("Build() driver = %#v", run.Tool.Driver)
	}
	if len(run.Tool.Driver.Rules) != 1 || len(run.Results) != 2 {
		t.Fatalf("Build() rules/results = %#v, %#v", run.Tool.Driver.Rules, run.Results)
	}
	if run.Results[0].Level != "error" || len(run.Results[0].Locations) != 1 ||
		len(run.Results[0].CodeFlows) != 1 {
		t.Fatalf("Build() first result = %#v", run.Results[0])
	}
	if run.Results[1].RuleIndex != 0 || run.Results[1].Level != "" {
		t.Fatalf(
			"Build() second rule index = %d, level = %q",
			run.Results[1].RuleIndex, run.Results[1].Level,
		)
	}
}

// TestBuilderDefaultsAndLevels verifies stable report defaults and severity mapping.
func TestBuilderDefaultsAndLevels(t *testing.T) {
	config := DefaultBuildConfig()
	if config.ToolName != "codeindex" || config.ToolVersion != "0.1.0" {
		t.Fatalf("DefaultBuildConfig() = %#v", config)
	}
	tests := map[string]string{
		"critical": "error",
		"HIGH":     "error",
		"medium":   "warning",
		"low":      "warning",
		"info":     "note",
		"unknown":  "note",
	}
	for severity, expected := range tests {
		if actual := Level(severity); actual != expected {
			t.Errorf("Level(%q) = %q", severity, actual)
		}
	}
}
