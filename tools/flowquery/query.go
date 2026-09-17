package flowquery

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// Query executes one canonical profile-driven path query.
func (s *Service) Query(ctx context.Context, req toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	if len(req.SourceIDs) == 0 || len(req.TargetIDs) == 0 {
		return toolscontract.FlowPathResult{}, toolscontract.ErrEmptyQuery
	}
	if !supportedProfile(req.Profile) {
		return toolscontract.FlowPathResult{}, fmt.Errorf("unsupported flow profile: %q", req.Profile)
	}
	filter := newScopeFilter(req)
	ids := append(append([]string(nil), req.SourceIDs...), req.TargetIDs...)
	existing, err := s.existingNodeIDs(ctx, ids, filter)
	if err != nil {
		return toolscontract.FlowPathResult{}, err
	}
	sources := existingIDs(req.SourceIDs, existing)
	targets := existingIDs(req.TargetIDs, existing)
	policy := querypolicy.Normalize(flowPolicy(req))
	if len(sources) == 0 || len(targets) == 0 {
		revision, revisionErr := graph_store.CurrentAnalysisRevision(ctx, s.store)
		if revisionErr != nil {
			return toolscontract.FlowPathResult{}, revisionErr
		}
		return s.project(ctx, req, policy, revision, existing, flowresult.Result{}, filter)
	}
	traversal, err := s.traversal(ctx)
	if err != nil {
		return toolscontract.FlowPathResult{}, err
	}
	queried, err := traversal.QueryContext(ctx, graphquery.QueryRequest{
		Starts: sources, Targets: targets, Direction: querypolicy.DirectionForward, Policy: policy,
	})
	if err != nil {
		return toolscontract.FlowPathResult{}, err
	}
	return s.project(ctx, req, policy, traversal.AnalysisRevision(), existing, flowresult.Normalize(queried, policy.IncludeEvidenceEdges), filter)
}

func flowPolicy(req toolscontract.FlowPathRequest) querypolicy.Policy {
	return querypolicy.Policy{
		Profile: req.Profile,
		Budget: querypolicy.Budget{
			MaxDepth: req.MaxDepth, MaxPaths: req.Limit, MaxEdges: req.ScanBudget,
			MaxCandidates: req.MaxCandidateBranches,
		},
		AllowedKinds: req.EdgeKinds, IncludeRouteHandlers: true, IncludeMethodDispatch: true,
		IncludeDynamicCandidates:   req.IncludeDynamicCandidates,
		IncludePotentialCandidates: req.IncludePotentialCandidates,
		Confidence:                 toConfidence(req.Confidence), IncludeEvidenceEdges: req.IncludeEvidenceEdges,
		ReturnMode: querypolicy.ReturnTopPaths,
	}
}

func existingIDs(ids []string, existing map[string]bool) []string {
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if existing[id] {
			result = append(result, id)
		}
	}
	return result
}

func supportedProfile(profile basetypes.FlowProfile) bool {
	return profile == basetypes.FlowCall || profile == basetypes.FlowData || profile == basetypes.FlowTaint
}

func toConfidence(filter toolscontract.ConfidenceFilter) querypolicy.ConfidenceFilter {
	result := querypolicy.ConfidenceFilter{Origins: append([]string(nil), filter.Origins...)}
	for _, state := range filter.States {
		result.States = append(result.States, querypolicy.ResolutionState(state))
	}
	return result
}
