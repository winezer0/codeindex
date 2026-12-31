package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/tools/flowquery"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// FindCallers returns callers reachable through the canonical call-flow profile.
func (s *Service) FindCallers(ctx context.Context, req toolscontract.CallQueryRequest) (toolscontract.CallQueryResult, error) {
	return s.findCalls(ctx, req, true)
}

// FindCallees returns callees reachable through the canonical call-flow profile.
func (s *Service) FindCallees(ctx context.Context, req toolscontract.CallQueryRequest) (toolscontract.CallQueryResult, error) {
	return s.findCalls(ctx, req, false)
}
func (s *Service) findCalls(ctx context.Context, req toolscontract.CallQueryRequest, reverse bool) (toolscontract.CallQueryResult, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	root, err := s.resolveNodeSearch(ctx, req.Symbol, filter)
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	limit := boundedLimit(req.Limit, req.Budget.MaxPaths)
	depth := boundedDepth(req.Depth, req.Budget.MaxDepth)
	scanBudget := boundedLimit(req.ScanBudget, req.Budget.MaxEdges)
	budget := normalizeBudget(limit, depth, scanBudget)
	service, err := s.flowQueryService()
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	direction := querypolicy.DirectionForward
	if reverse {
		direction = querypolicy.DirectionReverse
	}
	flowRequest := toolscontract.FlowPathRequest{
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			WorkspaceID:                filter.WorkspaceID,
			RepoPrefix:                 filter.RepoPrefix,
			ProjectID:                  filter.ProjectID,
			ScopeID:                    filter.ScopeID,
			MaxDepth:                   budget.maxDepth,
			ScanBudget:                 budget.scanBudget,
			Limit:                      req.Budget.MaxPaths,
			MaxNodes:                   req.Budget.MaxNodes,
			MaxStates:                  req.Budget.MaxStates,
			MaxNodeOccurrences:         req.Budget.MaxNodeOccurrences,
			MaxFanout:                  req.Budget.MaxFanout,
			MaxCandidateBranches:       positiveOrDefault(req.Budget.MaxCandidates, basetypes.DefaultPersistedCandidateLimit),
			Confidence:                 req.Confidence,
			IncludePotentialCandidates: req.IncludePotentialCandidates,
			IncludeDynamicCandidates:   req.IncludeDynamicCandidates,
		},
	}
	neighborhood, err := service.QueryNeighborhood(ctx, flowquery.NeighborhoodRequest{RootIDs: []string{root.ID}, Direction: direction, Flow: flowRequest})
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	queried := neighborhood.Query
	traversalFilter := filter
	traversalFilter.Package, traversalFilter.Language = "", ""
	relations, err := queryResultEdges(queried, reverse)
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	nodes, edges, boundaries, limited, err := s.mapCallRelations(ctx, root.ID, relations, traversalFilter, reverse, budget.limit)
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	reason := lastTruncationReason(queried.Truncation.Reasons)
	if reason == graphquery.TruncationMaxEdges {
		reason = toolscontract.TruncationReasonScanBudget
	}
	if limited {
		reason = toolscontract.TruncationReasonLimit
	}
	return toolscontract.CallQueryResult{
		Root: nodeInfo(root), Nodes: nodes, Edges: edges,
		Boundaries: boundaries, ScannedNodes: 1 + len(nodes), ScannedEdges: queried.Truncation.ScannedEdges,
		Truncated: queried.Truncation.Truncated || limited, TruncationReason: reason,
	}, nil
}

// boundedLimit applies the smaller positive request and system-policy limit.
func boundedLimit(requested, maximum int) int {
	if maximum <= 0 || (requested > 0 && requested <= maximum) {
		return requested
	}
	return maximum
}

// queryResultEdges retains binding alternatives when adapting native paths to call relations.
func queryResultEdges(result graphquery.QueryResult, reverse bool) ([]*basetypes.Edge, error) {
	seen := make(map[string]struct{})
	edges := make([]*basetypes.Edge, 0)
	collect := func(paths []graphquery.Path) error {
		for _, path := range paths {
			pathEdges := path.Edges
			if reverse {
				pathEdges = append([]*basetypes.Edge(nil), path.Edges...)
				for left, right := 0, len(pathEdges)-1; left < right; left, right = left+1, right-1 {
					pathEdges[left], pathEdges[right] = pathEdges[right], pathEdges[left]
				}
			}
			for _, edge := range pathEdges {
				if edge == nil {
					continue
				}
				key, err := edgeidentity.Edge(edge, false)
				if err != nil {
					return err
				}
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				edges = append(edges, edge)
			}
		}
		return nil
	}
	if err := collect(result.Paths); err != nil {
		return nil, err
	}
	if err := collect(result.BoundaryPaths); err != nil {
		return nil, err
	}
	return edges, nil
}

func (s *Service) mapCallRelations(ctx context.Context, rootID string, relations []*basetypes.Edge, filter toolscontract.ScopeFilter, reverse bool, limit int) ([]toolscontract.NodeInfo, []toolscontract.EdgeInfo, []toolscontract.PotentialSinkInfo, bool, error) {
	nodes := make([]toolscontract.NodeInfo, 0, limit)
	edges := make([]toolscontract.EdgeInfo, 0, limit)
	boundaries := make([]toolscontract.PotentialSinkInfo, 0)
	seen := map[string]struct{}{rootID: {}}
	for _, edge := range relations {
		if !reverse && isUnresolvedCallBoundary(edge) {
			boundaries = append(boundaries, potentialSinkInfo(edge))
			continue
		}
		nextID := edge.To
		if reverse {
			nextID = edge.From
		}
		node, err := readNode(ctx, s.store, nextID)
		if err != nil {
			return nil, nil, nil, false, err
		}
		if node == nil || !nodeMatchesScopeFilter(node, filter) {
			continue
		}
		if _, exists := seen[nextID]; !exists {
			if len(nodes) >= limit {
				return nodes, edges, boundaries, true, nil
			}
			seen[nextID] = struct{}{}
			nodes = append(nodes, nodeInfo(node))
		}
		edges = append(edges, edgeInfo(edge))
	}
	return nodes, edges, boundaries, false, nil
}

func isUnresolvedCallBoundary(edge *basetypes.Edge) bool {
	return edge != nil && edge.Kind == basetypes.EdgeCalls && repoutils.IsUnresolvedEdgeTarget(edge)
}

func toGraphQueryConfidence(filter toolscontract.ConfidenceFilter) querypolicy.ConfidenceFilter {
	result := querypolicy.ConfidenceFilter{Origins: append([]string(nil), filter.Origins...)}
	for _, state := range filter.States {
		result.States = append(result.States, querypolicy.ResolutionState(state))
	}
	return result
}
func callPathGapInfo(gap graphquery.CallPathGap) toolscontract.Gap {
	result := toolscontract.Gap{
		Code: gap.Code, From: gap.From, To: gap.To, BreakpointNodeID: gap.BreakpointNodeID,
		TargetNodeID: gap.TargetNodeID, Kind: gap.Kind, Origin: gap.Origin,
		Vias: append([]string(nil), gap.Vias...), DispatchReason: gap.DispatchReason, CandidateNodeIDs: append([]string(nil), gap.CandidateNodeIDs...),
		CandidateEvidence: append([]basetypes.CandidateEvidence(nil), gap.CandidateEvidence...),
		Confidence:        gap.Confidence,
		Truncated:         gap.Truncated, LowerBound: cloneIntPointer(gap.LowerBound),
	}
	for _, edge := range gap.EvidenceEdges {
		result.EvidenceEdges = append(result.EvidenceEdges, edgeInfo(edge))
	}
	if gap.BoundaryEdge != nil {
		boundary := edgeInfo(gap.BoundaryEdge)
		result.BoundaryEdge = &boundary
	}
	return result
}
func cloneIntPointer(value *int) *int {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
