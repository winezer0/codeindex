package queryserv

import (
	"context"
	"fmt"
	"slices"

	"github.com/winezer0/codeindex/graph/graphquery/fullvalueflow"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const discoveryInvalidBudget = "%w: discovery budgets must be between zero and %d"

// DiscoverValueFlowCandidates reuses native discovery on the current graph/overlay read lease.
// This operation does not extract, publish, or upgrade facts.
func (s *Service) DiscoverValueFlowCandidates(ctx context.Context, request toolscontract.ValueFlowDiscoveryRequest) (toolscontract.ValueFlowDiscoveryResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.ValueFlowDiscoveryResult{}, err
	}
	for _, value := range []int{request.Budget.MaxCandidates, request.Budget.MaxDepth, request.Budget.MaxNodes, request.Budget.MaxEdges, request.Budget.MaxFanout} {
		if value < 0 || value > toolscontract.MaxValueFlowDiscoveryWork {
			return toolscontract.ValueFlowDiscoveryResult{}, fmt.Errorf(discoveryInvalidBudget, toolscontract.ErrInvalidFlowQuery, toolscontract.MaxValueFlowDiscoveryWork)
		}
	}
	budget := fullvalueflow.NormalizeBudget(querypolicy.Budget{MaxCandidates: request.Budget.MaxCandidates, MaxDepth: request.Budget.MaxDepth, MaxNodes: request.Budget.MaxNodes, MaxEdges: request.Budget.MaxEdges, MaxFanout: request.Budget.MaxFanout})
	native, err := fullvalueflow.Resolve(ctx, s.store, request.EndpointIDs, budget)
	if err != nil {
		return toolscontract.ValueFlowDiscoveryResult{}, err
	}
	revision, err := s.AnalysisRevision(ctx)
	if err != nil {
		return toolscontract.ValueFlowDiscoveryResult{}, err
	}
	result := toolscontract.ValueFlowDiscoveryResult{
		SnapshotIdentity: identity, AnalysisRevision: revision,
		Budget:             toolscontract.ValueFlowDiscoveryBudget{MaxCandidates: budget.MaxCandidates, MaxDepth: budget.MaxDepth, MaxNodes: budget.MaxNodes, MaxEdges: budget.MaxEdges, MaxFanout: budget.MaxFanout},
		Candidates:         make([]toolscontract.ValueFlowDiscoveryCandidate, 0, len(native.Candidates)),
		MissingEndpointIDs: slices.Clone(native.MissingEndpointIDs), Truncation: queryprojection.TruncationFromNative(native.Truncation),
	}
	for _, candidate := range native.Candidates {
		result.Candidates = append(result.Candidates, toolscontract.ValueFlowDiscoveryCandidate{Node: queryprojection.EvidenceNodeInfoFromNode(candidate.Node), Score: candidate.Score, Reason: candidate.Reason, Evidence: slices.Clone(candidate.Evidence), Ambiguous: candidate.Ambiguous})
	}
	return result, ctx.Err()
}
