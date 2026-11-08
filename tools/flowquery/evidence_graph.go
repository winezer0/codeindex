package flowquery

import (
	"context"
	"slices"
	"sort"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// materializeEvidence projects referenced nodes and unique edges without a second traversal.
func (s *Service) materializeEvidence(ctx context.Context, evidence *toolscontract.FlowEvidence, existing map[string]bool) error {
	ids := make(map[string]bool)
	for id, present := range existing {
		if present {
			ids[id] = true
		}
	}
	// Paths and boundaries already own detached DTOs. Keep references while
	// deduplicating instead of copying the wide DTO into every map bucket.
	edges := make(map[string]*toolscontract.EdgeInfo)
	collect := func(nodes []string, relations []toolscontract.EdgeInfo) {
		for _, id := range nodes {
			ids[id] = true
		}
		for index := range relations {
			edge := &relations[index]
			ids[edge.From], ids[edge.To] = true, true
			edges[edgeInfoIdentity(relations[index:index+1])] = edge
		}
	}
	collect(nil, evidence.Edges)
	evidence.Edges = nil
	for _, path := range evidence.Paths {
		collect(path.NodeIDs, path.Edges)
	}
	for _, boundary := range evidence.PotentialPaths {
		collect(boundary.PrefixNodes, boundary.PrefixEdges)
		if boundary.BoundaryEdge != nil {
			collect(nil, []toolscontract.EdgeInfo{*boundary.BoundaryEdge})
		}
	}
	for _, gap := range evidence.Gaps {
		collect(gap.PrefixNodeIDs, gap.EvidenceEdges)
		if gap.BoundaryEdge != nil {
			collect(nil, []toolscontract.EdgeInfo{*gap.BoundaryEdge})
		}
	}
	delete(ids, "")
	orderedIDs := make([]string, 0, len(ids))
	for id := range ids {
		orderedIDs = append(orderedIDs, id)
	}
	sort.Strings(orderedIDs)
	nodes, err := s.store.GetNodesByIDsContext(ctx, orderedIDs)
	if err != nil {
		return err
	}
	for _, id := range orderedIDs {
		if node := nodes[id]; node != nil {
			evidence.Nodes = append(evidence.Nodes, queryprojection.EvidenceNodeInfoFromNode(node))
		}
	}
	keys := make([]string, 0, len(edges))
	for key := range edges {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		edge := *edges[key]
		edge.ID = stableEvidenceID(flowEdgeEvidenceKind, key)
		evidence.Edges = append(evidence.Edges, edge)
	}
	return nil
}

const flowEdgeEvidenceKind = "edge"

// effectiveOptions freezes the normalized policy, retaining request endpoint filters.
func effectiveOptions(options toolscontract.FlowQueryOptions, policy querypolicy.Policy) toolscontract.FlowQueryOptions {
	options.Profile = policy.Profile
	options.MaxDepth, options.Limit, options.ScanBudget = policy.Budget.MaxDepth, policy.Budget.MaxPaths, policy.Budget.MaxEdges
	options.MaxNodes, options.MaxStates = policy.Budget.MaxNodes, policy.Budget.MaxStates
	options.MaxFanout, options.MaxCandidateBranches = policy.Budget.MaxFanout, policy.Budget.MaxCandidates
	options.RouteHandlersProjection = string(querypolicy.ProjectionDisabled)
	if policy.IncludeRouteHandlers {
		options.RouteHandlersProjection = string(querypolicy.ProjectionEnabled)
	}
	options.MethodDispatchProjection = string(querypolicy.ProjectionDisabled)
	if policy.IncludeMethodDispatch {
		options.MethodDispatchProjection = string(querypolicy.ProjectionEnabled)
	}
	options.Packages, options.Languages = slices.Clone(options.Packages), slices.Clone(options.Languages)
	options.NodeKinds, options.EdgeKinds = slices.Clone(options.NodeKinds), slices.Clone(policy.AllowedKinds)
	options.Confidence.Origins = slices.Clone(policy.Confidence.Origins)
	options.Confidence.States = nil
	for _, state := range policy.Confidence.States {
		options.Confidence.States = append(options.Confidence.States, string(state))
	}
	options.SourceReturnIndexes = cloneSlotConstraints(policy.SourceReturnIndexes)
	options.TargetArgIndexes = cloneSlotConstraints(policy.TargetArgIndexes)
	options.TraversalBoundary = toolscontract.TraversalBoundaryFilter{
		ExternalModules: string(policy.TraversalBoundary.ExternalModules), StandardLibrary: string(policy.TraversalBoundary.StandardLibrary),
		CrossLanguage: string(policy.TraversalBoundary.CrossLanguage), SyntheticNodes: string(policy.TraversalBoundary.SyntheticNodes),
		ContractNodes: string(policy.TraversalBoundary.ContractNodes), ProjectionNodes: string(policy.TraversalBoundary.ProjectionNodes),
	}
	return options
}

// cloneSlotConstraints detaches query-owned endpoint constraints from caller maps.
func cloneSlotConstraints(input map[string][]int) map[string][]int {
	if input == nil {
		return nil
	}
	result := make(map[string][]int, len(input))
	for id, slots := range input {
		result[id] = slices.Clone(slots)
	}
	return result
}
