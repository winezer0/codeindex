package engine

import (
	"context"
	"fmt"
	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

const (
	repositoryIncomplete = "rule source discovery is incomplete: %v"
	discoveryExpression  = "."
)

// BuildRepositoryPlan freezes source inputs and rule definitions before execution.
// It borrows the existing graph session and uses the native text discovery authority.
func (e *Engine) BuildRepositoryPlan(ctx context.Context) (*plan.ScanPlan, error) {
	if err := e.ValidateModes(); err != nil {
		return nil, err
	}
	patterns := make([]textsearch.Pattern, 0, len(e.rules.Rules))
	modes := make([]rule.RuleMode, 0)
	seen := map[rule.RuleMode]bool{}
	for _, current := range e.rules.Rules {
		suffixes, err := current.TextSuffixes()
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, textsearch.Pattern{ID: current.ID, Expression: discoveryExpression, Extensions: suffixes})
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
	return e.BuildPlan(ctx, PlanInput{Modes: modes, Targets: targets})
}
