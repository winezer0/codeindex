package engine

import (
	"context"
	"fmt"
	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"strings"
)

const (
	repositoryIncomplete = "rule source discovery is incomplete: %v"
	discoveryExpression  = "."
)

// BuildRepositoryPlan freezes source inputs and rule definitions before execution.
// It borrows the existing graph session and uses the native text discovery authority.
// Optional rule IDs constrain candidates and participate in the selection identity.
func (e *Engine) BuildRepositoryPlan(ctx context.Context, ruleIDs ...string) (*plan.ScanPlan, error) {
	if err := e.ValidateModes(); err != nil {
		return nil, err
	}
	selected, err := e.rules.SelectIDs(ruleIDs)
	if err != nil {
		return nil, err
	}
	patterns := make([]textsearch.Pattern, 0, len(selected.Rules))
	seenSuffixes := make(map[string]bool)
	modes := make([]rule.RuleMode, 0)
	seen := map[rule.RuleMode]bool{}
	for _, current := range selected.Rules {
		suffixes, err := current.TextSuffixes()
		if err != nil {
			return nil, err
		}
		key := strings.Join(suffixes, "\x00")
		if !seenSuffixes[key] {
			patterns = append(patterns, textsearch.Pattern{ID: current.ID, Expression: discoveryExpression, Extensions: suffixes})
			seenSuffixes[key] = true
		}
		if !seen[current.GetMode()] {
			modes = append(modes, current.GetMode())
			seen[current.GetMode()] = true
		}
	}
	searcher, err := textsearch.New(textsearch.Options{})
	if err != nil {
		return nil, err
	}
	files, diagnostics, err := searcher.Discover(ctx, textsearch.Plan{Root: e.SourceRoot(), Patterns: patterns, Budget: e.TextSearchBudget(), Errors: textsearch.ErrorPartial,
		Policy: textsearch.FilePolicy{SkipSymlinks: true, SkipBinary: true, ExcludedDirs: []string{".git", ".codeindex"}}})
	if err != nil {
		return nil, err
	}
	if diagnostics.Truncated || len(diagnostics.Issues) > 0 {
		return nil, fmt.Errorf(repositoryIncomplete, diagnostics)
	}
	targets := make([]plan.Target, 0, len(files))
	for _, file := range files {
		targets = append(targets, plan.Target{Path: file.Path})
	}
	return e.BuildPlan(ctx, PlanInput{Modes: modes, Targets: targets, RuleIDs: ruleIDs})
}
