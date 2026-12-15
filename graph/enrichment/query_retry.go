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
	OnUpgradeStatuses     func([]FullValueFlowUpgradeStatus)
}

// RunFullValueFlowQuery coordinates staged discovery, one expansion and one query retry.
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
	if !request.Budget.Enabled {
		return nil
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
	candidates, err := discoverWithinBudget(ctx, discover, budget)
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
	if request.OnUpgradeStatuses != nil && capabilities.UpgradeStatus != nil {
		statuses := capabilities.UpgradeStatus.FullValueFlowUpgradeStatus(candidates)
		selected := make([]FullValueFlowUpgradeStatus, 0, len(statuses))
		for _, status := range statuses {
			if status.Budget == budget {
				selected = append(selected, status)
			}
		}
		request.OnUpgradeStatuses(selected)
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

const maxDiscoveryPasses = 4

// discoverWithinBudget grows conservative discovery limits up to the caller's hard bounds.
// Only a superseding complete discovery can clear earlier budget loss; read errors survive.
func discoverWithinBudget(ctx context.Context, discover func(context.Context, FullValueFlowBudget) ([]FullValueFlowCandidate, error), limit FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
	budget := limit
	defaults := DefaultFullValueFlowBudget()
	budget.MaxCandidates = min(limit.MaxCandidates, defaults.MaxCandidates)
	budget.MaxTraversalNodes = min(limit.MaxTraversalNodes, defaults.MaxTraversalNodes)
	budget.MaxTraversalEdges = min(limit.MaxTraversalEdges, defaults.MaxTraversalEdges)
	budget.MaxFunctionFanout = min(limit.MaxFunctionFanout, defaults.MaxFunctionFanout)
	for pass := 1; ; pass++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		candidates, err := discover(ctx, budget)
		var loss *CandidateDiscoveryError
		if !errors.As(err, &loss) || !onlyDiscoveryLoss(err) {
			return candidates, err
		}
		next := growDiscoveryBudget(budget, limit, loss.Truncation.Reasons)
		if next == budget || pass == maxDiscoveryPasses {
			return candidates, err
		}
		if pass == maxDiscoveryPasses-1 {
			next = limit
		}
		budget = next
	}
}

// growDiscoveryBudget increases only exhausted dimensions without changing semantic depth.
func growDiscoveryBudget(budget, limit FullValueFlowBudget, reasons []string) FullValueFlowBudget {
	for _, reason := range reasons {
		switch reason {
		case graphquery.TruncationMaxCandidates:
			budget.MaxCandidates = growDiscoveryLimit(budget.MaxCandidates, limit.MaxCandidates)
		case graphquery.TruncationMaxNodes:
			budget.MaxTraversalNodes = growDiscoveryLimit(budget.MaxTraversalNodes, limit.MaxTraversalNodes)
		case graphquery.TruncationMaxEdges:
			budget.MaxTraversalEdges = growDiscoveryLimit(budget.MaxTraversalEdges, limit.MaxTraversalEdges)
		case graphquery.TruncationMaxFanout:
			budget.MaxFunctionFanout = growDiscoveryLimit(budget.MaxFunctionFanout, limit.MaxFunctionFanout)
		}
	}
	return budget
}

// growDiscoveryLimit doubles one positive bound without overflow or exceeding its limit.
func growDiscoveryLimit(value, limit int) int {
	return value + min(value, limit-value)
}

// QueryCapabilities lists optional native expansion ports without implying their availability.
type QueryCapabilities struct {
	FullValueFlow     FullValueFlowUpgrader
	BudgetedFullValue BudgetedFullValueFlowUpgrader
	CandidateResolver FullValueFlowCandidateResolver
	UpgradeStatus     FullValueFlowUpgradeStatusProvider
}

// optionalQueryError suppresses only explicit optional-capability unavailability.
func optionalQueryError(err error) error {
	if onlyUnavailable(err) {
		return nil
	}
	return err
}
