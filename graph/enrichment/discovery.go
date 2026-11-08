package enrichment

import (
	"context"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const discoveryIncompleteMessage = "full value flow candidate discovery is incomplete"

// CandidateDiscoveryError retains bounded discovery loss alongside useful candidates.
type CandidateDiscoveryError struct{ Truncation toolscontract.QueryTruncation }

// Error describes incomplete discovery without interpreting it as absence.
func (err *CandidateDiscoveryError) Error() string { return discoveryIncompleteMessage }

// CandidatesFromDiscovery preserves the native discovery identity, uncertainty and limits.
func CandidatesFromDiscovery(native toolscontract.ValueFlowDiscoveryResult) ([]FullValueFlowCandidate, error) {
	result := make([]FullValueFlowCandidate, 0, len(native.Candidates))
	for _, candidate := range native.Candidates {
		result = append(result, FullValueFlowCandidate{FilePath: candidate.Node.FilePath, FunctionID: candidate.Node.ID,
			Language: candidate.Node.Language, Score: candidate.Score, Reason: string(candidate.Reason),
			Evidence: append([]string(nil), candidate.Evidence...), Ambiguous: candidate.Ambiguous,
			Revision: native.AnalysisRevision.CacheKey()})
	}
	if native.Truncation.Truncated {
		loss := native.Truncation
		loss.Reasons = append([]string(nil), loss.Reasons...)
		return result, &CandidateDiscoveryError{Truncation: loss}
	}
	return result, nil
}

// DiscoveryRequest applies all discovery limits without changing parser expansion limits.
func DiscoveryRequest(ids []string, budget FullValueFlowBudget) toolscontract.ValueFlowDiscoveryRequest {
	budget = NormalizeFullValueFlowBudget(budget)
	return toolscontract.ValueFlowDiscoveryRequest{EndpointIDs: append([]string(nil), ids...), Budget: toolscontract.ValueFlowDiscoveryBudget{
		MaxCandidates: budget.MaxCandidates, MaxDepth: budget.MaxTraversalDepth,
		MaxNodes: budget.MaxTraversalNodes, MaxEdges: budget.MaxTraversalEdges, MaxFanout: budget.MaxFunctionFanout}}
}

// DiscoveryQuery is the read-only native candidate discovery contract.
type DiscoveryQuery interface {
	DiscoverValueFlowCandidates(context.Context, toolscontract.ValueFlowDiscoveryRequest) (toolscontract.ValueFlowDiscoveryResult, error)
}
