package enrichment

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// FullValueFlowRetry supplies one query and optional endpoint-specific candidate discovery.
// Query reports whether its result is eligible for one bounded expansion and retry.
type FullValueFlowRetry struct {
	Query                 func(context.Context) (bool, error)
	Discover              func(context.Context, FullValueFlowBudget) ([]FullValueFlowCandidate, error)
	EndpointIDs           []string
	Budget                FullValueFlowBudget
	OnDiscoveryIncomplete func(toolscontract.QueryTruncation)
}

// RunFullValueFlowQuery coordinates the single query, bounded expansion and single retry policy.
// The provider owns revision-aware coalescing and upgrade status persistence.
func RunFullValueFlowQuery(ctx context.Context, capabilities QueryCapabilities, request FullValueFlowRetry) error {
	if ctx == nil || request.Query == nil {
		return toolscontract.ErrCapabilityUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	eligible, err := request.Query(ctx)
	if err != nil || !eligible {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if capabilities.FullValueFlow == nil && capabilities.BudgetedFullValue == nil {
		return nil
	}
	budget := NormalizeFullValueFlowBudget(request.Budget)
	discover := request.Discover
	if discover == nil && capabilities.CandidateResolver != nil {
		discover = func(ctx context.Context, budget FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
			return capabilities.CandidateResolver.ResolveFullValueFlowCandidates(ctx, request.EndpointIDs, budget)
		}
	}
	if discover == nil {
		return nil
	}
	candidates, err := discover(ctx, budget)
	var discoveryLoss toolscontract.QueryTruncation
	defer func() {
		if discoveryLoss.Truncated && request.OnDiscoveryIncomplete != nil {
			request.OnDiscoveryIncomplete(discoveryLoss)
		}
	}()
	if err != nil {
		var incomplete *CandidateDiscoveryError
		if !errors.As(err, &incomplete) || !onlyDiscoveryLoss(err) || request.OnDiscoveryIncomplete == nil {
			return optionalQueryError(err)
		}
		discoveryLoss = incomplete.Truncation
	}
	candidates = NormalizeFullValueFlowCandidates(candidates)
	if len(candidates) > budget.MaxCandidates {
		discoveryLoss.Truncated = true
		discoveryLoss.Reasons = NormalizeGapCodes(append(discoveryLoss.Reasons, graphquery.TruncationMaxCandidates))
		if request.OnDiscoveryIncomplete == nil {
			return &CandidateDiscoveryError{Truncation: discoveryLoss}
		}
		candidates = candidates[:budget.MaxCandidates]
	}
	if len(candidates) == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if capabilities.BudgetedFullValue != nil {
		err = capabilities.BudgetedFullValue.UpgradeFullValueFlowWithBudget(ctx, candidates, budget)
	} else {
		err = capabilities.FullValueFlow.UpgradeFullValueFlow(ctx, candidates)
	}
	if err != nil && !onlyUnavailable(err) {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = request.Query(ctx)
	return err
}

// QueryCapabilities lists optional native expansion ports without implying their availability.
type QueryCapabilities struct {
	FullValueFlow     FullValueFlowUpgrader
	BudgetedFullValue BudgetedFullValueFlowUpgrader
	CandidateResolver FullValueFlowCandidateResolver
}

// optionalQueryError suppresses only explicit optional-capability unavailability.
func optionalQueryError(err error) error {
	if onlyUnavailable(err) {
		return nil
	}
	return err
}
