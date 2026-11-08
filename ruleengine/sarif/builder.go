package sarif

import (
	"fmt"
	"strings"

	gosarif "github.com/git-pkgs/sarif"
)

// Location represents a source code location for SARIF output.
type Location struct {
	FilePath  string
	StartLine int
	EndLine   int
}

// FlowHop represents a single hop in a code flow path.
type FlowHop struct {
	FilePath  string
	StartLine int
	EndLine   int
}

// Finding is an engine-agnostic intermediate representation for SARIF output.
// Both scanengine and auditflow map their domain findings to this type.
type Finding struct {
	RuleID   string
	Message  string
	Severity string // critical, high, medium, low, info
	Category string
	Location Location
	// CodeFlow is the ordered list of hops (call chain / taint propagation).
	CodeFlow []FlowHop
}

// BuildConfig configures the SARIF report builder.
type BuildConfig struct {
	ToolName    string
	ToolVersion string
}

const (
	defaultToolName    = "codeindex"
	defaultToolVersion = "0.1.0"
)

// DefaultBuildConfig returns the default portable scanner build config.
func DefaultBuildConfig() BuildConfig {
	return BuildConfig{ToolName: defaultToolName, ToolVersion: defaultToolVersion}
}

// Build generates a SARIF v2.1.0 JSON string from engine-agnostic findings.
func Build(cfg BuildConfig, findings []Finding) (string, error) {
	ruleIdx := make(map[string]int)
	var rules []gosarif.ReportingDescriptor
	for _, f := range findings {
		if _, ok := ruleIdx[f.RuleID]; !ok {
			ruleIdx[f.RuleID] = len(rules)
			rules = append(rules, gosarif.ReportingDescriptor{
				ID:               f.RuleID,
				Name:             f.RuleID,
				ShortDescription: gosarif.MultiformatMessageString{Text: f.RuleID},
				FullDescription: gosarif.MultiformatMessageString{
					Text: fmt.Sprintf("[%s] %s", f.Category, f.RuleID),
				},
				DefaultConfiguration: gosarif.ReportingConfiguration{
					Level: Level(f.Severity),
				},
			})
		}
	}

	var results []gosarif.Result
	for _, f := range findings {
		result := gosarif.Result{
			RuleID:    f.RuleID,
			RuleIndex: ruleIdx[f.RuleID],
			Level:     Level(f.Severity),
			Message:   gosarif.Message{Text: f.Message},
		}

		if f.Location.FilePath != "" {
			result.Locations = append(result.Locations, gosarif.Location{
				PhysicalLocation: gosarif.PhysicalLocation{
					ArtifactLocation: gosarif.ArtifactLocation{URI: f.Location.FilePath},
					Region: gosarif.Region{
						StartLine: f.Location.StartLine,
						EndLine:   f.Location.EndLine,
					},
				},
			})
		}

		if len(f.CodeFlow) > 0 {
			tfls := buildFlowLocations(f.CodeFlow)
			if len(tfls) > 0 {
				result.CodeFlows = append(result.CodeFlows, gosarif.CodeFlow{
					ThreadFlows: []gosarif.ThreadFlow{{Locations: tfls}},
				})
			}
		}

		results = append(results, result)
	}

	report := &gosarif.Log{
		SchemaURI: "https://raw.githubusercontent.com/oasis-tcs/sarif-spec/master/Schemata/sarif-schema-2.1.0.json",
		Version:   "2.1.0",
		Runs: []gosarif.Run{{
			Tool: gosarif.Tool{
				Driver: gosarif.ToolComponent{
					Name:    cfg.ToolName,
					Version: cfg.ToolVersion,
					Rules:   rules,
				},
			},
			Results: results,
		}},
	}

	data, err := gosarif.Marshal(report, true)
	if err != nil {
		return "", fmt.Errorf("sarif build: %w", err)
	}
	return string(data), nil
}

// buildFlowLocations converts flow hops to SARIF thread flow locations.
func buildFlowLocations(hops []FlowHop) []gosarif.ThreadFlowLocation {
	var tfls []gosarif.ThreadFlowLocation
	for _, hop := range hops {
		if hop.FilePath == "" {
			continue
		}
		tfls = append(tfls, gosarif.ThreadFlowLocation{
			Location: gosarif.Location{
				PhysicalLocation: gosarif.PhysicalLocation{
					ArtifactLocation: gosarif.ArtifactLocation{URI: hop.FilePath},
					Region:           gosarif.Region{StartLine: hop.StartLine, EndLine: hop.EndLine},
				},
			},
		})
	}
	return tfls
}

// Level maps a severity string to a SARIF level.
func Level(severity string) string {
	switch strings.ToLower(severity) {
	case "critical", "high":
		return "error"
	case "medium", "low":
		return "warning"
	default:
		return "note"
	}
}
