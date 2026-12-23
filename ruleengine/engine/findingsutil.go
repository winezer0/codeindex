package engine

import (
	"fmt"
	"sort"
	"strings"

	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// sortFindings sorts findings by severity (most severe first).
func sortFindings(findings []*types.Finding) {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i] == nil {
			return false
		}
		if findings[j] == nil {
			return true
		}
		oi, _ := rule.SeverityRank(findings[i].Severity)
		oj, _ := rule.SeverityRank(findings[j].Severity)
		if oi != oj {
			return oi < oj
		}
		if findings[i].RuleName != findings[j].RuleName {
			return findings[i].RuleName < findings[j].RuleName
		}
		return findingStableIdentity(findings[i]) < findingStableIdentity(findings[j])
	})
}

// dedupFindings removes exact raw-path duplicates before semantic path retention.
func dedupFindings(findings []*types.Finding) []*types.Finding {
	if len(findings) <= 1 {
		return findings
	}
	seen := make(map[string]*types.Finding, len(findings))
	var unidentified []*types.Finding
	for _, f := range findings {
		if f == nil {
			continue
		}
		key := findingIdentity(f)
		if key == "" {
			unidentified = append(unidentified, f)
			continue
		}
		if existing, ok := seen[key]; ok {
			if preferredFinding(f, existing) {
				seen[key] = f
			}
		} else {
			seen[key] = f
		}
	}
	result := make([]*types.Finding, len(unidentified), len(unidentified)+len(seen))
	copy(result, unidentified)
	for _, f := range seen {
		result = append(result, f)
	}
	sortFindings(result)
	return result
}

// findingIdentity returns a deterministic mode-aware identity for a finding.
func findingIdentity(f *types.Finding) string {
	if f == nil {
		return ""
	}
	pathIdentity := rawPathFingerprint(f.Path)
	if len(f.Path) > 0 && pathIdentity == "" {
		return ""
	}
	sourceID, targetID := "", ""
	if f.Subject != nil {
		sourceID = f.Subject.ID
	}
	if f.Target != nil {
		targetID = f.Target.ID
	}
	var builder strings.Builder
	parts := []string{
		f.RuleID, string(f.RuleType), f.RootID, string(f.QueryShape), sourceID, targetID, f.FilePath,
		fmt.Sprint(f.StartLine), fmt.Sprint(f.EndLine),
		fmt.Sprint(f.StartColumn), fmt.Sprint(f.EndColumn),
		f.PatternUsed, pathIdentity,
	}
	for _, part := range parts {
		writeIdentityPart(&builder, part)
	}
	return builder.String()
}

// findingStableIdentity provides a total deterministic ordering for tied findings.
func findingStableIdentity(f *types.Finding) string {
	if f == nil {
		return ""
	}
	return fmt.Sprintf("%s\x00%.17g\x00%s\x00%s\x00%s", findingIdentity(f), f.Confidence, f.Message, f.MinOrigin, f.ResolutionState)
}

// selectFindings removes exact duplicates and applies the configured path policy.
func (e *Engine) selectFindings(findings []*types.Finding) []*types.Finding {
	if e.config.PathRetention == PathRetentionExactChainDedup {
		var paths, direct []*types.Finding
		for _, finding := range findings {
			if finding == nil {
				continue
			}
			if len(finding.Path) == 0 {
				direct = append(direct, finding)
			} else {
				paths = append(paths, finding)
			}
		}
		return retainPaths(append(paths, dedupFindings(direct)...), e.config.PathRetention)
	}
	return retainPaths(dedupFindings(findings), e.config.PathRetention)
}
