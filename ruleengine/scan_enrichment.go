package ruleengine

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/pkg/pathsecurity"
	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type preparedExpansion struct {
	source   Enhancement
	snapshot *string
	loss     *toolscontract.QueryTruncation
}

// UpgradeFullValueFlowWithBudget reuses completed discovery when the native coordinator supports it.
func (prepared preparedExpansion) UpgradeFullValueFlowWithBudget(ctx context.Context, candidates []enrichment.FullValueFlowCandidate, budget enrichment.FullValueFlowBudget) error {
	if source, ok := prepared.source.(interface {
		UpgradeDiscovered(context.Context, enrichment.DiscoveredRequest) error
	}); ok {
		return source.UpgradeDiscovered(ctx, enrichment.DiscoveredRequest{BuildRequest: enrichment.BuildRequest{Candidates: candidates, Budget: budget}, SnapshotIdentity: *prepared.snapshot, Truncation: *prepared.loss})
	}
	return prepared.source.UpgradeFullValueFlowWithBudget(ctx, candidates, budget)
}

// enhanceRules performs publication only after the first-pass read leases have all returned.
func enhanceRules(ctx context.Context, request Request, result *Result, indexes []int) {
	if request.Enhancement == nil {
		return
	}
	for _, index := range indexes {
		current, item := request.Code.Rules[index], &result.Rules[index]
		if !executionEligible(current, *item) {
			continue
		}
		err := enhanceRule(ctx, request, current, item)
		item.Error = errors.Join(item.Error, err)
		item.Incomplete = item.Incomplete || err != nil
	}
}

// enhanceRule preserves partial results and reprepares changed snapshots before bounded discovery.
func enhanceRule(ctx context.Context, request Request, current *rule.Rule, item *RuleResult) error {
	policy := FlowPolicy{CallDepth: request.Options.MaxDepth, TaintDepth: request.Options.MaxDepth}
	if request.Policy != nil {
		policy = *request.Policy
	}
	snapshot := executionSnapshot(*item)
	var loss toolscontract.QueryTruncation
	queried := false
	ports := enrichment.QueryCapabilities{BudgetedFullValue: preparedExpansion{source: request.Enhancement, snapshot: &snapshot, loss: &loss}}
	return enrichment.RunFullValueFlowQuery(ctx, ports, enrichment.FullValueFlowRetry{
		Budget: policy.Budget(current),
		Query: func(ctx context.Context) (bool, error) {
			if queried {
				err := request.Session.WithService(ctx, func(source *queryserv.Service) error {
					resetExecution(item)
					executeRule(ctx, source, request, item, current)
					return nil
				})
				if err != nil {
					return false, err
				}
			}
			queried = true
			return executionEligible(current, *item), retryReadError(item.Error)
		},
		Discover: func(ctx context.Context, budget enrichment.FullValueFlowBudget) ([]enrichment.FullValueFlowCandidate, error) {
			var candidates []enrichment.FullValueFlowCandidate
			err := request.Session.WithService(ctx, func(source *queryserv.Service) error {
				identity, err := source.SnapshotIdentity(ctx)
				if err != nil {
					return err
				}
				if identity != executionSnapshot(*item) {
					resetExecution(item)
					executeRule(ctx, source, request, item, current)
					if err := retryReadError(item.Error); err != nil {
						return err
					}
					if !executionEligible(current, *item) {
						return nil
					}
				}
				snapshot = executionSnapshot(*item)
				discovery := enrichment.DiscoveryRequest(executionOwners(*item), budget)
				discovery.ExpectedSnapshotIdentity = snapshot
				native, err := source.DiscoverValueFlowCandidates(ctx, discovery)
				if err != nil {
					return err
				}
				loss = native.Truncation
				candidates, err = enrichment.CandidatesFromDiscovery(native)
				candidates = slices.DeleteFunc(candidates, func(candidate enrichment.FullValueFlowCandidate) bool {
					return !candidateWithinRoot(request.Code.Root, candidate.FilePath)
				})
				return err
			})
			return candidates, err
		},
		OnDiscoveryIncomplete: func(loss toolscontract.QueryTruncation) {
			loss.Reasons = append([]string(nil), loss.Reasons...)
			item.Discovery, item.Incomplete = &loss, true
		},
	})
}

// executionSnapshot returns the native preparation identity, never a reconstructed node fingerprint.
func executionSnapshot(item RuleResult) string {
	if item.Node != nil {
		return item.Node.Prepared.SnapshotIdentity
	}
	if item.Code != nil {
		return item.Code.Prepared.SnapshotIdentity
	}
	return ""
}

// resetExecution keeps the original text scan while dropping graph identities from the retired snapshot.
func resetExecution(item *RuleResult) {
	text, scanned := item.Text, item.ScannedFiles
	*item = RuleResult{Text: text, ScannedFiles: scanned}
}

// executionOwners selects endpoint identities already proven to have a native callable owner.
func executionOwners(item RuleResult) []string {
	var endpoints []pathmatch.Endpoint
	if item.Node != nil {
		endpoints = append(endpoints, item.Node.Prepared.Sources...)
		endpoints = append(endpoints, item.Node.Prepared.Sinks...)
	}
	if item.Code != nil {
		for _, endpoint := range append(append([]codegraph.Endpoint(nil), item.Code.Prepared.Sources...), item.Code.Prepared.Sinks...) {
			endpoints = append(endpoints, endpoint.Endpoint)
		}
	}
	var ids []string
	for _, endpoint := range endpoints {
		if endpoint.ID != "" && endpoint.Owner != nil && !slices.Contains(ids, endpoint.ID) {
			ids = append(ids, endpoint.ID)
		}
	}
	return ids
}

// executionEligible limits automatic expansion to paired candidates without an existing usable path.
func executionEligible(current *rule.Rule, item RuleResult) bool {
	if current == nil || len(current.Sources) == 0 || len(current.Sinks) == 0 {
		return false
	}
	if item.Node != nil && item.Node.Pair != nil {
		return pairExpansionEligible(current, *item.Node.Pair)
	}
	if item.Code != nil {
		for _, flow := range item.Code.Flows {
			if flow.Pair != nil && pairExpansionEligible(current, *flow.Pair) {
				return true
			}
		}
	}
	return false
}

// pairExpansionEligible shares the public native evidence policy with interactive flow queries.
func pairExpansionEligible(current *rule.Rule, result pathmatch.PairResult) bool {
	profile := basetypes.FlowTaint
	switch current.GetMode() {
	case rule.ModeCF:
		profile = basetypes.FlowCall
	case rule.ModeTF:
	default:
		return false
	}
	return enrichment.PairFlowRetryEligible(profile, toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Paths: result.Paths, Gaps: result.Gaps}, Pairs: result.Pairs,
	})
}

// retryReadError defers preparation-only uncertainty while retaining joined backend failures.
func retryReadError(err error) error {
	if preparation, ok := err.(*graphmatch.PreparationError); ok && preparation.Cause == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var failures []error
		for _, cause := range joined.Unwrap() {
			failures = append(failures, retryReadError(cause))
		}
		return errors.Join(failures...)
	}
	return err
}

// candidateWithinRoot applies source inventory containment without changing endpoint admission policy.
func candidateWithinRoot(root, file string) bool {
	if root == "" {
		return true
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	return pathsecurity.IsWithin(root, file)
}
