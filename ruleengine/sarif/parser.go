// Package sarif provides SARIF v2.1.0 report parsing and building utilities.
//
// Backed by github.com/git-pkgs/sarif for full spec compliance.
// This package is a thin adapter: parse external SARIF into a simplified Vuln list,
// and build SARIF from engine findings.
package sarif

import (
	"fmt"
	"os"

	gosarif "github.com/git-pkgs/sarif"
)

// Vuln is a simplified vulnerability extracted from a SARIF report.
type Vuln struct {
	RuleID    string `json:"rule_id"`
	Message   string `json:"message"`
	Severity  string `json:"severity"`
	FilePath  string `json:"file_path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

// ParseSarifFile parses a SARIF file and returns a list of vulnerabilities.
func ParseSarifFile(path string) ([]Vuln, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("sarif: read %s: %w", path, err)
	}
	return ParseSarifJSON(data)
}

// ParseSarifJSON parses SARIF JSON byte data.
func ParseSarifJSON(data []byte) ([]Vuln, error) {
	report, err := gosarif.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("sarif: parse json: %w", err)
	}
	if report.Version == "" || len(report.Runs) == 0 {
		return nil, fmt.Errorf("sarif: invalid report: no runs")
	}
	vulns := extractVulns(report)
	if vulns == nil {
		vulns = []Vuln{}
	}
	return vulns, nil
}

// LoadReport loads a full SARIF report for advanced use cases.
func LoadReport(path string) (*gosarif.Log, error) {
	report, err := gosarif.Load(path)
	if err != nil {
		return nil, fmt.Errorf("sarif: open %s: %w", path, err)
	}
	return report, nil
}

// extractVulns flattens all runs/results into a simplified Vuln list.
func extractVulns(report *gosarif.Log) []Vuln {
	var vulns []Vuln
	for _, run := range report.Runs {
		for _, result := range run.Results {
			v := Vuln{
				RuleID:   result.RuleID,
				Severity: MapLevel(result.Level),
				Message:  result.Message.Text,
			}
			if len(result.Locations) > 0 {
				loc := result.Locations[0]
				v.FilePath = loc.PhysicalLocation.ArtifactLocation.URI
				v.StartLine = loc.PhysicalLocation.Region.StartLine
				v.EndLine = loc.PhysicalLocation.Region.EndLine
			}
			vulns = append(vulns, v)
		}
	}
	return vulns
}

// MapLevel converts a SARIF level string to a severity label.
func MapLevel(level string) string {
	switch level {
	case "error":
		return "high"
	case "warning":
		return "medium"
	case "note":
		return "low"
	default:
		return "info"
	}
}
