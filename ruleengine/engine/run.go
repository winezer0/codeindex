package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

const ruleExecutionErrorFormat = "rule %q: %v"

// RuleExecutionError retains rule identity separately from its execution diagnostic.
type RuleExecutionError struct {
	RuleID   string
	RuleName string
	Cause    error
}

// Error preserves the rule-local execution context.
func (err *RuleExecutionError) Error() string {
	return fmt.Sprintf(ruleExecutionErrorFormat, err.RuleName, err.Cause)
}

// Unwrap exposes cancellation, preparation and incomplete execution evidence.
func (err *RuleExecutionError) Unwrap() error { return err.Cause }

// RuleRunOptions selects modes and whether partial results survive independent rule failures.
type RuleRunOptions struct {
	Modes           []rule.RuleMode
	ContinueOnError bool
}

// Run executes every configured rule and retains independent partial results.
func (e *Engine) Run() ([]*types.Finding, error) { return e.RunWithContext(context.Background()) }

// RunWithContext executes all rules with cancellation support.
func (e *Engine) RunWithContext(ctx context.Context) ([]*types.Finding, error) {
	findings, _, err := e.RunWithDiagnostics(ctx)
	return findings, err
}

// RunWithDiagnostics scans source files once and returns shared search accounting.
func (e *Engine) RunWithDiagnostics(ctx context.Context) ([]*types.Finding, textsearch.Diagnostics, error) {
	if err := e.validateRun(ctx, e.ruleModes()...); err != nil {
		return nil, textsearch.Diagnostics{}, err
	}
	rules := make([]*rule.Rule, len(e.rules.Rules))
	for index := range e.rules.Rules {
		rules[index] = &e.rules.Rules[index]
	}
	result := ruleengine.Scan(ctx, e.scanRequest(rules))
	findings, err := e.collectResults(ctx, rules, result, true)
	return findings, result.TextDiagnostics, err
}

// RunByRuleTypes executes the requested modes with the original fail-fast result contract.
func (e *Engine) RunByRuleTypes(modes ...rule.RuleMode) ([]*types.Finding, error) {
	return e.RunByRuleTypesWithContext(context.Background(), modes...)
}

// RunByRuleTypesWithContext executes the requested rule modes with cancellation support.
func (e *Engine) RunByRuleTypesWithContext(ctx context.Context, modes ...rule.RuleMode) ([]*types.Finding, error) {
	return e.RunRuleModes(ctx, RuleRunOptions{Modes: modes})
}

// RunRuleModes applies native execution to the selected immutable rule subset.
func (e *Engine) RunRuleModes(ctx context.Context, options RuleRunOptions) ([]*types.Finding, error) {
	if err := e.validateRun(ctx, options.Modes...); err != nil {
		return nil, err
	}
	var rules []*rule.Rule
	for index := range e.rules.Rules {
		current := &e.rules.Rules[index]
		if containsMode(options.Modes, current.GetMode()) {
			rules = append(rules, current)
		}
	}
	request := e.scanRequest(rules)
	if !options.ContinueOnError {
		request.Workers = 1
		request.StopOnError = true
	}
	return e.collectResults(ctx, rules, ruleengine.Scan(ctx, request), options.ContinueOnError)
}

// collectResults selects deterministic findings and retains structured execution errors.
func (e *Engine) collectResults(ctx context.Context, rules []*rule.Rule, result ruleengine.Result, keepGoing bool) ([]*types.Finding, error) {
	var findings []*types.Finding
	var failures []error
	for index, item := range result.Rules {
		findings = append(findings, item.Findings...)
		if err := nativeExecutionError(item); err != nil {
			failures = append(failures, &RuleExecutionError{RuleID: rules[index].ID, RuleName: rules[index].Name, Cause: err})
			if !keepGoing {
				selected, err := e.selectFindings(ctx, findings)
				return selected, errors.Join(append(failures, err)...)
			}
		}
	}
	selected, selectionErr := e.selectFindings(ctx, findings)
	findings = selected
	failures = append(failures, selectionErr)
	if ctx.Err() == nil {
		failures = append(failures, e.extractSnippets(findings))
	}
	return findings, errors.Join(append(failures, ctx.Err())...)
}

// nativeExecutionError retains raw evidence when native scanning could not establish completeness.
func nativeExecutionError(item ruleengine.RuleResult) error {
	if item.Incomplete && (item.Node != nil || item.Code != nil) {
		return &types.RuleExecutionError{Node: item.Node, Code: item.Code, Discovery: item.Discovery, Cause: item.Error}
	}
	return item.Error
}

// containsMode checks a caller-selected mode without normalizing or widening it.
func containsMode(modes []rule.RuleMode, mode rule.RuleMode) bool {
	for _, current := range modes {
		if current == mode {
			return true
		}
	}
	return false
}

// validateRun checks configuration, selected rules and cancellation before execution.
func (e *Engine) validateRun(ctx context.Context, modes ...rule.RuleMode) error {
	if ctx == nil {
		return fmt.Errorf(contextRequiredMessage)
	}
	if err := e.ValidateModes(modes...); err != nil {
		return err
	}
	if err := e.validateRules(modes); err != nil {
		return err
	}
	return ctx.Err()
}
