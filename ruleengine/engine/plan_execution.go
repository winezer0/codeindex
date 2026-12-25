package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine"
	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// PlanInput contains caller-frozen targets and selected modes for one engine plan.
type PlanInput struct {
	Modes   []rule.RuleMode
	Targets []plan.Target
	RuleIDs []string
}

// ExecutionStatus describes the completeness of one planned rule execution.
type ExecutionStatus = plan.ExecutionStatus

const (
	ExecutionCompleted     = plan.ExecutionCompleted
	ExecutionNotApplicable = plan.ExecutionNotApplicable
	ExecutionFailed        = plan.ExecutionFailed
	ExecutionCancelled     = plan.ExecutionCancelled
	ExecutionTruncated     = plan.ExecutionTruncated
	ExecutionIncomplete    = plan.ExecutionIncomplete
)

// FailureStage identifies the execution boundary that produced a failure.
type FailureStage string

const (
	FailureStageRule    FailureStage = "rule"
	FailureStageTarget  FailureStage = "target"
	FailureStageExecute FailureStage = "execute"
)

const snippetExtractionFailed = "snippet_extraction_failed"
const rulePlanChangedCode = "rule_plan_candidates_changed"

// RuleExecution records rule-level evidence for one planned execution.
type RuleExecution struct {
	RuleID        string          `json:"rule_id"`
	Mode          rule.RuleMode   `json:"mode"`
	EligibleFiles int             `json:"eligible_files"`
	ScannedFiles  int             `json:"scanned_files"`
	FindingCount  int             `json:"finding_count"`
	Status        ExecutionStatus `json:"status"`
	Duration      time.Duration   `json:"-"`
}

// TargetFailure records one stable execution failure without parsing log text.
type TargetFailure struct {
	GraphPreparation *graphmatch.Prepared      `json:"graph_preparation,omitempty"`
	CodePreparation  *codegraph.Prepared       `json:"code_preparation,omitempty"`
	NativeExecution  *types.RuleExecutionError `json:"native_execution,omitempty"`
	RuleID           string                    `json:"rule_id"`
	FilePath         string                    `json:"file_path,omitempty"`
	Stage            FailureStage              `json:"stage"`
	Code             string                    `json:"code"`
	Message          string                    `json:"message"`
}

// ScanExecutionReport records all findings and execution completeness for a ScanPlan.
type ScanExecutionReport struct {
	Selection     plan.SelectionSummary           `json:"selection"`
	ExpectedRules []plan.RuleIdentity             `json:"expected_rules"`
	SchemaVersion string                          `json:"schema_version"`
	PlanDigest    string                          `json:"plan_digest"`
	Rules         []RuleExecution                 `json:"rules"`
	Findings      []*types.Finding                `json:"findings"`
	Failures      []TargetFailure                 `json:"failures"`
	Diagnostics   []TargetFailure                 `json:"diagnostics,omitempty"`
	TextSearch    *TextSearchExecutionDiagnostics `json:"text_search,omitempty"`
}

// TextSearchExecutionDiagnostics records deterministic shared text-search accounting.
type TextSearchExecutionDiagnostics struct {
	ScannedFiles  int      `json:"scanned_files"`
	ScannedBytes  int64    `json:"scanned_bytes"`
	PatternChecks int64    `json:"pattern_checks"`
	SkippedFiles  int      `json:"skipped_files"`
	FailedFiles   int      `json:"failed_files"`
	Truncated     bool     `json:"truncated"`
	Reasons       []string `json:"reasons,omitempty"`
}

// BuildPlan freezes selected engine rules and caller-provided source targets.
func (e *Engine) BuildPlan(ctx context.Context, input PlanInput) (*plan.ScanPlan, error) {
	if ctx == nil {
		return nil, fmt.Errorf(contextRequiredMessage)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := e.ValidateModes(); err != nil {
		return nil, err
	}
	if e == nil || e.rules == nil {
		return nil, fmt.Errorf(rulesRequiredMessage)
	}
	return plan.Build(plan.Input{
		SourceRoot: e.config.SourceRoot, Modes: input.Modes,
		Rules: append([]rule.Rule{}, e.rules.Rules...), Targets: input.Targets, RuleIDs: input.RuleIDs,
	})
}

// ExecutePlan executes every applicable frozen rule through one native text scan.
func (e *Engine) ExecutePlan(ctx context.Context, value *plan.ScanPlan) (*ScanExecutionReport, error) {
	if ctx == nil {
		return nil, fmt.Errorf(contextRequiredMessage)
	}
	if value == nil || strings.TrimSpace(value.Digest) == "" {
		return nil, fmt.Errorf(planRequiredMessage)
	}
	if e == nil || e.rules == nil {
		return nil, fmt.Errorf(rulesRequiredMessage)
	}
	report := &ScanExecutionReport{SchemaVersion: plan.SchemaVersion, PlanDigest: value.Digest}
	if err := value.Validate(); err != nil {
		return report, err
	}
	report.Selection, report.ExpectedRules = value.Selection, value.ExpectedRules()
	if err := ctx.Err(); err != nil && len(value.Rules) == 0 {
		report.Failures = append(report.Failures, TargetFailure{Stage: FailureStageExecute, Code: contextCancelledCode, Message: err.Error()})
		return report, err
	}
	var candidateErr error
	if ctx.Err() == nil {
		candidateErr = value.ValidateCandidates(e.rules.Rules)
		if candidateErr != nil {
			report.Failures = append(report.Failures, TargetFailure{Stage: FailureStageRule, Code: rulePlanChangedCode, Message: candidateErr.Error()})
		}
	}
	byID := engineRulesByID(e.rules.Rules)
	var selected []*rule.Rule
	var positions []int
	for _, planned := range value.Rules {
		execution := RuleExecution{RuleID: planned.ID, Mode: planned.Mode, EligibleFiles: len(value.FileSets[planned.FileSet])}
		index := len(report.Rules)
		report.Rules = append(report.Rules, execution)
		if err := ctx.Err(); err != nil {
			report.Rules[index].Status = ExecutionCancelled
			report.Failures = append(report.Failures, TargetFailure{RuleID: planned.ID, Stage: FailureStageExecute, Code: contextCancelledCode, Message: err.Error()})
			continue
		}
		if candidateErr != nil {
			report.Rules[index].Status = ExecutionFailed
			continue
		}
		current, exists := byID[planned.ID]
		if !exists {
			report.Rules[index].Status = ExecutionFailed
			report.Failures = append(report.Failures, TargetFailure{RuleID: planned.ID, Stage: FailureStageRule, Code: ruleMissingCode, Message: ruleMissingMessage})
			continue
		}
		selected = append(selected, current)
		positions = append(positions, index)
	}
	if len(selected) > 0 {
		request := e.scanRequest(selected)
		request.Code.Frozen, request.Code.Files = true, value.Files
		result := ruleengine.Scan(ctx, request)
		diagnostics := result.TextDiagnostics
		report.TextSearch = &TextSearchExecutionDiagnostics{
			ScannedFiles: diagnostics.ScannedFiles, ScannedBytes: diagnostics.ScannedBytes,
			PatternChecks: diagnostics.PatternChecks, SkippedFiles: diagnostics.SkippedFiles, FailedFiles: diagnostics.FailedFiles,
			Truncated: diagnostics.Truncated, Reasons: append([]string(nil), diagnostics.Reasons...),
		}
		for index, item := range result.Rules {
			execution := &report.Rules[positions[index]]
			execution.ScannedFiles, execution.FindingCount = item.ScannedFiles, len(item.Findings)
			execution.Duration = item.Duration
			execution.Status = ExecutionCompleted
			report.Findings = append(report.Findings, item.Findings...)
			err := nativeExecutionError(item)
			if err == nil {
				continue
			}
			// Semantic uncertainty is retained separately from execution failures.
			if native, ok := err.(*types.RuleExecutionError); ok && native.EvidenceUncertain() {
				report.Diagnostics = append(report.Diagnostics, TargetFailure{RuleID: selected[index].ID, Stage: FailureStageExecute, Code: types.RuleEvidenceUncertainCode, Message: types.RuleEvidenceUncertainMessage, NativeExecution: native})
				continue
			}
			if selected[index].GetLocate() == rule.LocateCode {
				failures, _, status := regexFailures(selected[index].ID, value.FilesForRule(value.Rules[positions[index]]), err)
				report.Failures = append(report.Failures, failures...)
				execution.Status = status
				continue
			}
			failures, status := graphFailures(selected[index].ID, err)
			report.Failures = append(report.Failures, failures...)
			execution.Status = status
		}
	}
	selectedFindings, selectionErr := e.selectFindings(ctx, report.Findings)
	report.Findings = selectedFindings
	if selectionErr != nil {
		report.Failures = append(report.Failures, TargetFailure{Stage: FailureStageExecute, Code: queryDedupFailed, Message: selectionErr.Error()})
	}
	if ctx.Err() == nil {
		if err := e.extractSnippets(report.Findings); err != nil {
			report.Failures = append(report.Failures, TargetFailure{Stage: FailureStageExecute, Code: snippetExtractionFailed, Message: err.Error()})
		}
	}
	sortFailures(report.Failures)
	return report, errors.Join(executionReportError(*report), selectionErr, ctx.Err())
}

// engineRulesByID resolves only the caller's frozen rule identities.
func engineRulesByID(values []rule.Rule) map[string]*rule.Rule {
	result := make(map[string]*rule.Rule, len(values))
	for index := range values {
		result[values[index].ID] = &values[index]
	}
	return result
}

// graphFailures converts graph execution errors to stable plan evidence.
func graphFailures(ruleID string, err error) ([]TargetFailure, ExecutionStatus) {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var failures []TargetFailure
		status := ExecutionIncomplete
		for _, cause := range joined.Unwrap() {
			items, itemStatus := graphFailures(ruleID, cause)
			failures = append(failures, items...)
			if itemStatus == ExecutionCancelled || (status != ExecutionCancelled && itemStatus == ExecutionFailed) {
				status = itemStatus
			}
		}
		return failures, status
	}
	status := ExecutionIncomplete
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		status = ExecutionCancelled
	}
	var nativeExecution *types.RuleExecutionError
	if errors.As(err, &nativeExecution) {
		return []TargetFailure{{RuleID: ruleID, Stage: FailureStageExecute, Code: types.RuleExecutionIncompleteCode, Message: err.Error(), NativeExecution: nativeExecution}}, status
	}
	var failures []TargetFailure
	var codePreparation *codegraph.PreparationError
	if errors.As(err, &codePreparation) {
		failures = append(failures, TargetFailure{RuleID: ruleID, Stage: FailureStageExecute, Code: codegraph.PreparationIncompleteCode,
			Message: codePreparation.Error(), CodePreparation: &codePreparation.Result})
	}
	var preparation *graphmatch.PreparationError
	if errors.As(err, &preparation) {
		failures = append(failures, TargetFailure{RuleID: ruleID, Stage: FailureStageExecute, Code: graphmatch.PreparationIncompleteCode,
			Message: err.Error(), GraphPreparation: &preparation.Result})
	}
	if len(failures) > 0 {
		return failures, status
	}
	code := graphExecutionFailedCode
	status = ExecutionFailed
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		code = contextCancelledCode
		status = ExecutionCancelled
	}
	return []TargetFailure{{RuleID: ruleID, Stage: FailureStageExecute, Code: code, Message: err.Error()}}, status
}

func regexFailures(ruleID string, files []plan.PlannedFile, err error) ([]TargetFailure, int, ExecutionStatus) {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var failures []TargetFailure
		scanned, status := len(files), ExecutionIncomplete
		for _, cause := range joined.Unwrap() {
			items, itemScanned, itemStatus := regexFailures(ruleID, files, cause)
			failures = append(failures, items...)
			scanned = min(scanned, itemScanned)
			status = mergeFailureStatus(status, itemStatus)
		}
		return failures, scanned, status
	}
	var preparation *codegraph.PreparationError
	var nativeExecution *types.RuleExecutionError
	if errors.As(err, &preparation) || errors.As(err, &nativeExecution) {
		failures, status := graphFailures(ruleID, err)
		var textFailure *codematch.IncompleteScanError
		if !errors.As(err, &textFailure) {
			return failures, len(files), status
		}
		textFailures, scanned, textStatus := regexFailures(ruleID, files, textFailure)
		if status != ExecutionCancelled {
			status = textStatus
		}
		return append(failures, textFailures...), scanned, status
	}
	var incomplete *codematch.IncompleteScanError
	if errors.As(err, &incomplete) {
		failures := make([]TargetFailure, 0, len(incomplete.Issues))
		failedFiles := make(map[string]struct{}, len(incomplete.Issues))
		status := ExecutionTruncated
		for _, issue := range incomplete.Issues {
			code := regexIssueCode(issue.Code)
			failures = append(failures, TargetFailure{RuleID: ruleID, FilePath: issue.FilePath, Stage: FailureStageTarget, Code: code, Message: issue.Reason})
			failedFiles[issue.FilePath] = struct{}{}
			if code != matchLimitReachedCode && code != codematch.IssueBudget {
				status = ExecutionFailed
			}
		}
		return failures, max(0, len(files)-len(failedFiles)), status
	}
	code := ruleExecutionFailedCode
	status := ExecutionFailed
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		code = contextCancelledCode
		status = ExecutionCancelled
	}
	return []TargetFailure{{RuleID: ruleID, Stage: FailureStageExecute, Code: code, Message: err.Error()}}, 0, status
}

// mergeFailureStatus retains cancellation and hard failure ahead of bounded uncertainty.
func mergeFailureStatus(current, next ExecutionStatus) ExecutionStatus {
	for _, status := range []ExecutionStatus{ExecutionCancelled, ExecutionFailed, ExecutionTruncated, ExecutionIncomplete} {
		if current == status || next == status {
			return status
		}
	}
	return current
}

// regexIssueCode maps structured native diagnostics without parsing display messages.
func regexIssueCode(code string) string {
	switch code {
	case textsearch.IssueSourceChanged:
		return textsearch.IssueSourceChanged
	case textsearch.IssueMatchLimit:
		return matchLimitReachedCode
	case codematch.IssueBudget:
		return codematch.IssueBudget
	default:
		return fileReadFailedCode
	}
}

func sortFailures(values []TargetFailure) {
	sort.Slice(values, func(i, j int) bool {
		left := string(values[i].Stage) + "\x00" + values[i].RuleID + "\x00" + values[i].FilePath + "\x00" + values[i].Code
		right := string(values[j].Stage) + "\x00" + values[j].RuleID + "\x00" + values[j].FilePath + "\x00" + values[j].Code
		return left < right
	})
}

func executionReportError(report ScanExecutionReport) error {
	if len(report.Failures) == 0 {
		return nil
	}
	return fmt.Errorf(executionIncompleteMessage, len(report.Failures))
}
