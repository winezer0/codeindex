// Package ruleengine exposes portable Rule scanning over the public CodeIndex Session.
// Rule corpora, index publication, model review and report formatting are caller-owned.
package ruleengine

import (
	"context"
	"errors"
	"time"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	contextRequired = "rule engine: context is required"
	ruleRequired    = "rule engine: rule is required"
	sessionRequired = "rule engine: a shared query session is required for graph rules"
)

// Request contains caller-owned rules, a frozen optional source inventory and one shared query owner.
// Code.Rules contains both CODE and NODE rules in the desired result order.
type Request struct {
	Code          codematch.Request
	Session       *queryserv.Session
	Scope         toolscontract.ScopeFilter
	Options       toolscontract.FlowQueryOptions
	EndpointLimit int
	Workers       int
	Policy        *FlowPolicy
	Enhancement   Enhancement
	StopOnError   bool
}

// RuleResult retains raw text, graph evidence and errors independently of candidate count.
type RuleResult struct {
	Findings     []*finding.Finding             `json:"findings,omitempty"`
	Text         []codematch.Match              `json:"text,omitempty"`
	Node         *graphmatch.Execution          `json:"node,omitempty"`
	Code         *codegraph.Execution           `json:"code,omitempty"`
	ScannedFiles int                            `json:"scanned_files"`
	Duration     time.Duration                  `json:"-"`
	Incomplete   bool                           `json:"incomplete"`
	Discovery    *toolscontract.QueryTruncation `json:"discovery,omitempty"`
	Error        error                          `json:"-"`
}

// Result is position-aligned with Request.Code.Rules and does not imply a vulnerability verdict.
type Result struct {
	Rules           []RuleResult           `json:"rules"`
	TextDiagnostics textsearch.Diagnostics `json:"text_diagnostics"`
}

// Scan scans CODE patterns once and executes graph work through the caller-owned Session.
// Sequential graph rules share one snapshot lease; concurrent workers reuse their own leases.
// A failed rule retains its partial evidence and does not discard independent rules' results.
func Scan(ctx context.Context, request Request) Result {
	result := Result{Rules: make([]RuleResult, len(request.Code.Rules))}
	if ctx == nil {
		failPending(&result, nil, errors.New(contextRequired))
		return result
	}
	if err := ctx.Err(); err != nil {
		failPending(&result, nil, err)
		return result
	}
	code := request.Code
	code.Rules = nil
	var codeIndexes, graphIndexes []int
	for index, current := range request.Code.Rules {
		err := validateRule(current)
		if err != nil {
			result.Rules[index].Error, result.Rules[index].Incomplete = err, true
			continue
		}
		if current.GetLocate() == rule.LocateCode {
			code.Rules = append(code.Rules, current)
			codeIndexes = append(codeIndexes, index)
		}
		if current.GetMode() != rule.ModeNone {
			graphIndexes = append(graphIndexes, index)
		}
	}
	text := codematch.Execute(ctx, code)
	result.TextDiagnostics = text.Diagnostics
	for offset, index := range codeIndexes {
		result.Rules[index].Text = text.Matches[offset]
		result.Rules[index].ScannedFiles = text.ScannedFiles[offset]
		result.Rules[index].Error = text.Errors[offset]
		result.Rules[index].Incomplete = text.Errors[offset] != nil
		if request.Code.Rules[index].GetMode() == rule.ModeNone {
			for _, match := range result.Rules[index].Text {
				result.Rules[index].Findings = append(result.Rules[index].Findings, finding.FromText(request.Code.Rules[index], match))
			}
		}
	}
	if len(graphIndexes) == 0 {
		return result
	}
	if request.Session == nil {
		failPending(&result, graphIndexes, errors.New(sessionRequired))
		return result
	}
	if request.StopOnError {
		executeUntilFailure(ctx, request, &result, graphIndexes)
		return result
	}
	if request.Workers > 1 {
		executeConcurrent(ctx, request, &result, graphIndexes)
		enhanceRules(ctx, request, &result, graphIndexes)
		return result
	}
	err := request.Session.WithService(ctx, func(source *queryserv.Service) error {
		for _, index := range graphIndexes {
			if err := ctx.Err(); err != nil {
				return err
			}
			executeRule(ctx, source, request, &result.Rules[index], request.Code.Rules[index])
		}
		return nil
	})
	if err != nil {
		failPending(&result, graphIndexes, err)
	}
	enhanceRules(ctx, request, &result, graphIndexes)
	return result
}

// Enhancement supplies optional native owner discovery and bounded deterministic expansion.
type Enhancement interface {
	enrichment.BudgetedFullValueFlowUpgrader
}

// validateRule enforces the same format contract used by YAML and JSON consumers.
func validateRule(current *rule.Rule) error {
	if current == nil {
		return errors.New(ruleRequired)
	}
	return current.Validate()
}

// failPending marks unavailable graph work without replacing completed independent results.
func failPending(result *Result, indexes []int, err error) {
	if indexes == nil {
		indexes = make([]int, len(result.Rules))
		for index := range indexes {
			indexes[index] = index
		}
	}
	for _, index := range indexes {
		item := &result.Rules[index]
		if item.Node == nil && item.Code == nil {
			item.Error, item.Incomplete = errors.Join(item.Error, err), true
		}
	}
}
