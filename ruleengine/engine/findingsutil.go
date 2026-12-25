package engine

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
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

// selectFindings consolidates direct matches and passes graph evidence to the sole ordered executor.
func (e *Engine) selectFindings(ctx context.Context, findings []*types.Finding) ([]*types.Finding, error) {
	var paths, direct []*types.Finding
	for _, f := range findings {
		if f == nil {
			continue
		}
		if len(f.Path) == 0 {
			direct = append(direct, f)
		} else {
			paths = append(paths, f)
		}
	}
	inputs := append(paths, dedupFindings(direct)...)
	options := chaindedup.Options{Scheme: e.config.QueryDedup, Steps: e.config.QueryDedupSteps}
	steps, err := options.ResolveSteps()
	if err != nil {
		return inputs, err
	}
	if e.resources.Session != nil && (slices.Contains(steps, chaindedup.StepFunctionFlow) || slices.Contains(steps, chaindedup.StepNearbyLine)) {
		var selected []*types.Finding
		err := e.resources.Session.WithService(ctx, func(s *queryserv.Service) error {
			var err error
			selected, err = deduplicatePaths(ctx, inputs, options, s)
			return err
		})
		if err != nil {
			return inputs, err
		}
		return selected, nil
	}
	return deduplicatePaths(ctx, inputs, options, toolscontract.ChainFactsService(nil))
}
