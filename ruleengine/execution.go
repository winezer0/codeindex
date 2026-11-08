package ruleengine

import (
	"context"
	"errors"
	"sync"

	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
)

const executionStoppedMessage = "rule engine: graph execution stopped after an earlier rule failure"

// ErrExecutionStopped distinguishes an unexecuted rule from a complete negative result.
var ErrExecutionStopped = errors.New(executionStoppedMessage)

// executeUntilFailure completes each optional expansion before admitting the next graph rule.
func executeUntilFailure(ctx context.Context, request Request, result *Result, indexes []int) {
	for index, current := range request.Code.Rules {
		item := &result.Rules[index]
		if item.Error == nil && current != nil && current.GetMode() != rule.ModeNone {
			err := request.Session.WithService(ctx, func(source *queryserv.Service) error {
				executeRule(ctx, source, request, item, current)
				return nil
			})
			if err != nil {
				item.Error, item.Incomplete = errors.Join(item.Error, err), true
			}
			enhanceRules(ctx, request, result, []int{index})
		}
		if item.Error != nil || item.Incomplete {
			var pending []int
			for _, next := range indexes {
				if next > index {
					pending = append(pending, next)
				}
			}
			if len(pending) > 0 {
				failPending(result, pending, ErrExecutionStopped)
			}
			return
		}
	}
}

// executeRule consumes one leased service and keeps rule-local evidence independent of failures.
func executeRule(ctx context.Context, source *queryserv.Service, request Request, item *RuleResult, current *rule.Rule) {
	options := request.Options
	if request.Policy != nil {
		defaults := request.Policy.Options(current)
		if options.MaxDepth == 0 {
			options.MaxDepth = defaults.MaxDepth
		}
		if options.MaxNodes == 0 {
			options.MaxNodes = defaults.MaxNodes
		}
		if options.MaxCandidateBranches == 0 {
			options.MaxCandidateBranches = defaults.MaxCandidateBranches
		}
		if options.Limit == 0 {
			options.Limit = defaults.Limit
		}
	}
	if current.GetLocate() == rule.LocateCode {
		executed, err := codegraph.Execute(ctx, source, codegraph.ExecuteRequest{Request: codegraph.Request{Rule: current, Matches: item.Text, SourceRoot: request.Code.Root, Scope: request.Scope}, Options: options})
		item.Code, item.Error = &executed, errors.Join(item.Error, err)
		item.Incomplete = item.Incomplete || executed.Incomplete || err != nil
		item.Findings = finding.FromCode(current, item.Text, executed, err)
		return
	}
	executed, err := graphmatch.Execute(ctx, source, graphmatch.ExecuteRequest{Request: graphmatch.Request{Rule: current, Scope: request.Scope, EndpointLimit: request.EndpointLimit}, Options: options})
	item.Node, item.Error = &executed, err
	item.Incomplete = executed.Candidates.Incomplete || err != nil
	item.Findings = finding.FromNode(current, executed)
}

// executeConcurrent bounds active read leases while each worker owns a distinct result position.
func executeConcurrent(ctx context.Context, request Request, result *Result, indexes []int) {
	workers := min(request.Workers, len(indexes))
	jobs := make(chan int)
	var group sync.WaitGroup
	for range workers {
		group.Go(func() {
			for index := range jobs {
				err := request.Session.WithService(ctx, func(source *queryserv.Service) error {
					executeRule(ctx, source, request, &result.Rules[index], request.Code.Rules[index])
					return nil
				})
				if err != nil {
					item := &result.Rules[index]
					item.Error, item.Incomplete = errors.Join(item.Error, err), true
				}
			}
		})
	}
	for _, index := range indexes {
		select {
		case jobs <- index:
		case <-ctx.Done():
			close(jobs)
			group.Wait()
			failPending(result, indexes, ctx.Err())
			return
		}
	}
	close(jobs)
	group.Wait()
}
