package flowquery

import (
	"context"
	"slices"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// QueryFlowNeighborhood exposes root-scoped outcomes over one canonical traversal.
func (s *Service) QueryFlowNeighborhood(ctx context.Context, req toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	flow := toolscontract.FlowPathRequest{FlowQueryOptions: req.FlowQueryOptions}
	traced, err := s.QueryNeighborhood(ctx, NeighborhoodRequest{
		RootIDs: req.RootIDs, Direction: querypolicy.Direction(req.Direction), Flow: flow, PreferEntrypoints: req.StopAtEntrypoints,
	})
	if err != nil {
		return toolscontract.FlowNeighborhoodResult{}, err
	}
	normalized := flowresult.Normalize(traced.Query, traced.Policy.IncludeEvidenceEdges)
	projected, err := s.project(ctx, projectionInput{
		Request: flow, Policy: traced.Policy, Revision: traced.Revision, Existing: traced.Existing, Traced: normalized, RootEdges: traced.Query.RootEdges,
	})
	if err != nil {
		return toolscontract.FlowNeighborhoodResult{}, err
	}
	projected.EntrypointDiscovery = traced.EntrypointDiscovery
	result := toolscontract.FlowNeighborhoodResult{FlowEvidence: projected.FlowEvidence, Direction: req.Direction}
	// One-sided exploration cannot prove both endpoint value bindings.
	for index := range result.Paths {
		if result.Paths[index].Classification == toolscontract.FlowPathVerified {
			result.Paths[index].Classification = toolscontract.FlowPathCandidate
		}
	}
	for _, root := range req.RootIDs {
		outcome := neighborhoodRoot(root, traced.Existing[root], result)
		for _, edge := range traced.Query.RootEdges[root] {
			identity, err := edgeInfoIdentity([]toolscontract.EdgeInfo{edgeInfo(edge)})
			if err != nil {
				return toolscontract.FlowNeighborhoodResult{}, err
			}
			outcome.EdgeIDs = append(outcome.EdgeIDs, stableEvidenceID(flowEdgeEvidenceKind, identity))
		}
		if req.Profile != basetypes.FlowTaint && req.Profile != basetypes.FlowData && outcome.State == toolscontract.FlowRootNoPath && len(outcome.EdgeIDs) > 0 {
			outcome.State = toolscontract.FlowRootFound
		}
		if _, evaluated := traced.Query.RootEdges[root]; evaluated && outcome.State == toolscontract.FlowRootNotEvaluated {
			outcome.State = toolscontract.FlowRootIncomplete
		}
		result.Roots = append(result.Roots, outcome)
	}
	if req.StopAtEntrypoints {
		retainUnknownRoots(&result)
	}
	return result, nil
}

// retainUnknownRoots keeps isolated and cycle-only operations available for local source analysis.
func retainUnknownRoots(result *toolscontract.FlowNeighborhoodResult) {
	for index := range result.Roots {
		root := &result.Roots[index]
		if root.State == toolscontract.FlowRootMissing || len(root.PathIDs) > 0 || slices.Contains(result.EffectiveOptions.BoundaryNodeIDs, root.RootID) {
			continue
		}
		gap := toolscontract.Gap{Code: toolscontract.GapEntrypointUnknown, Nature: analysiscontract.DiagnosticMissing,
			Scope: analysiscontract.GapScopeRoot, From: root.RootID, BreakpointNodeID: root.RootID, PrefixNodeIDs: []string{root.RootID}}
		gap.ID = stableEvidenceID("gap", gap.Code, root.RootID)
		result.Gaps = append(result.Gaps, gap)
		root.GapIDs = append(root.GapIDs, gap.ID)
		// A completed search without callers remains an execution outcome, not proof of source safety.
	}
}

// neighborhoodRoot links only evidence belonging to this request root.
func neighborhoodRoot(root string, exists bool, result toolscontract.FlowNeighborhoodResult) toolscontract.FlowRootResult {
	out := toolscontract.FlowRootResult{RootID: root, State: toolscontract.FlowRootNoPath}
	for _, path := range result.Paths {
		if pathRoot(path.NodeIDs, result.Direction) == root {
			out.PathIDs = append(out.PathIDs, path.ID)
		}
	}
	for _, boundary := range result.PotentialPaths {
		ids := boundary.PrefixNodes
		if boundary.BoundaryEdge != nil {
			ids = append(slices.Clone(ids), boundary.BoundaryEdge.To)
		}
		if pathRoot(ids, result.Direction) == root {
			out.BoundaryIDs = append(out.BoundaryIDs, boundary.ID)
		}
	}
	for _, gap := range result.Gaps {
		if analysiscontract.NormalizeDiagnosticNature(gap.Nature, gap.Code, gap.Truncated) != analysiscontract.DiagnosticFiltered && neighborhoodGapRoot(gap) == root {
			out.GapIDs = append(out.GapIDs, gap.ID)
		}
	}
	switch {
	case !exists:
		out.State = toolscontract.FlowRootMissing
	case len(out.PathIDs) > 0:
		out.State = toolscontract.FlowRootFound
	case result.Truncated && result.TruncationReason == graphquery.TruncationPathBudget:
		out.State = toolscontract.FlowRootNotEvaluated
	case result.Truncated || len(out.GapIDs) > 0 || len(out.BoundaryIDs) > 0 || neighborhoodHasGlobalGap(result.Gaps):
		out.State = toolscontract.FlowRootIncomplete
	}
	return out
}

// pathRoot respects the source-to-target path order of reverse queries.
func pathRoot(ids []string, direction toolscontract.FlowDirection) string {
	if len(ids) == 0 {
		return ""
	}
	if direction == toolscontract.FlowDirectionReverse {
		return ids[len(ids)-1]
	}
	return ids[0]
}

// neighborhoodGapRoot reads the traversal's originating start, also for reverse queries.
func neighborhoodGapRoot(gap toolscontract.Gap) string {
	if gap.Scope == analysiscontract.GapScopeQuery {
		return ""
	}
	if len(gap.PrefixNodeIDs) > 0 {
		return gap.PrefixNodeIDs[0]
	}
	return gap.From
}

// neighborhoodHasGlobalGap keeps query-wide uncertainty without attaching it to an arbitrary root.
func neighborhoodHasGlobalGap(gaps []toolscontract.Gap) bool {
	for _, gap := range gaps {
		if gap.Scope == analysiscontract.GapScopeQuery && analysiscontract.GapAffectsCompleteness(gap.Nature, gap.Code, gap.Truncated) {
			return true
		}
	}
	return false
}
