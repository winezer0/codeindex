package flowquery

import (
	"context"
	"slices"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// materializeEvidence projects referenced nodes and unique edges without a second traversal.
func (s *Service) materializeEvidence(ctx context.Context, evidence *toolscontract.FlowEvidence, existing map[string]bool) error {
	return s.materializeEvidenceCached(ctx, evidence, existing, &flowIdentityCache{})
}

// materializeEvidenceCached preserves full binding identities and merges only annotations.
func (s *Service) materializeEvidenceCached(ctx context.Context, evidence *toolscontract.FlowEvidence, existing map[string]bool, identities *flowIdentityCache) error {
	ids := make(map[string]bool)
	for id, present := range existing {
		if present {
			ids[id] = true
		}
	}
	// Paths and boundaries already own detached DTOs. Keep references while
	// deduplicating instead of copying the wide DTO into every map bucket.
	edges := make(map[string]*toolscontract.EdgeInfo)
	collect := func(nodes []string, relations []toolscontract.EdgeInfo) error {
		for _, id := range nodes {
			ids[id] = true
		}
		for index := range relations {
			edge := &relations[index]
			ids[edge.From], ids[edge.To] = true, true
			key, err := identities.sequence(relations[index : index+1])
			if err != nil {
				return err
			}
			if previous, exists := edges[key]; exists {
				merged := *previous
				merged.Meta = edgeidentity.MergeAnnotations(previous.Meta, edge.Meta)
				merged.Vias = basetypes.MergeVias(previous.Vias, edge.Vias)
				edge = &merged
			}
			edges[key] = edge
		}
		return nil
	}
	if err := collect(nil, evidence.Edges); err != nil {
		return err
	}
	evidence.Edges = nil
	for _, path := range evidence.Paths {
		if err := collect(path.NodeIDs, path.Edges); err != nil {
			return err
		}
	}
	for _, boundary := range evidence.PotentialPaths {
		if err := collect(boundary.PrefixNodes, boundary.PrefixEdges); err != nil {
			return err
		}
		if boundary.BoundaryEdge != nil {
			if err := collect(nil, []toolscontract.EdgeInfo{*boundary.BoundaryEdge}); err != nil {
				return err
			}
		}
	}
	for _, gap := range evidence.Gaps {
		if err := collect(gap.PrefixNodeIDs, gap.EvidenceEdges); err != nil {
			return err
		}
		if gap.BoundaryEdge != nil {
			if err := collect(nil, []toolscontract.EdgeInfo{*gap.BoundaryEdge}); err != nil {
				return err
			}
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
	options.BoundaryNodeIDs = slices.Clone(policy.BoundaryNodeIDs)
	options.Profile = policy.Profile
	options.MaxDepth, options.Limit, options.ScanBudget = policy.Budget.MaxDepth, policy.Budget.MaxPaths, policy.Budget.MaxEdges
	options.MaxNodes, options.MaxStates = policy.Budget.MaxNodes, policy.Budget.MaxStates
	options.MaxNodeOccurrences = policy.Budget.MaxNodeOccurrences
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
	options.TargetOrigins = make(map[string][]string, len(policy.TargetOrigins))
	for target, origins := range policy.TargetOrigins {
		options.TargetOrigins[target] = slices.Clone(origins)
	}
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
