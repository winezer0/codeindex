package queryserv

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/repoutils"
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
	root, err := s.resolveNodeWithFilter(ctx, req.Symbol, filter)
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	budget := normalizeBudget(req.Limit, req.Depth, req.ScanBudget)
	engine, err := s.graphQueryEngine(ctx)
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	queried, err := engine.Traverse.QueryRelations(ctx, graphquery.RelationQueryRequest{
		NodeID: root.ID, Profile: basetypes.FlowCall, Reverse: reverse,
		Budget:     querypolicy.Budget{MaxDepth: budget.maxDepth, MaxEdges: budget.scanBudget, MaxCandidates: basetypes.DefaultPersistedCandidateLimit},
		Confidence: toGraphQueryConfidence(req.Confidence), IncludePotentialCandidates: req.IncludePotentialCandidates, IncludeDynamicCandidates: req.IncludeDynamicCandidates,
		Scope: graphquery.NodeScope{WorkspaceID: filter.WorkspaceID, RepoPrefix: filter.RepoPrefix, ProjectID: filter.ProjectID, ScopeID: filter.ScopeID, Package: filter.Package, Language: filter.Language},
	})
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	nodes, edges, boundaries, limited, err := s.mapCallRelations(ctx, root.ID, queried.Edges, filter, reverse, budget.limit)
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	reason := lastTruncationReason(queried.Truncation.Reasons)
	if reason == graphquery.TruncationMaxEdges {
		reason = truncationScanBudget
	}
	if limited {
		reason = truncationLimit
	}
	return toolscontract.CallQueryResult{
		Root: nodeInfo(root), Nodes: nodes, Edges: edges,
		Boundaries: boundaries, ScannedNodes: 1 + len(nodes), ScannedEdges: queried.Truncation.ScannedEdges,
		Truncated: queried.Truncation.Truncated || limited, TruncationReason: reason,
	}, nil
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
	return edge != nil && edge.Kind == basetypes.EdgeCalls && repoutils.IsUnresolvedTarget(edge.To)
}

// TraceCallPath returns bounded call paths between two symbols.
func (s *Service) TraceCallPath(ctx context.Context, req toolscontract.CallPathRequest) (toolscontract.CallPathResult, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	source, err := s.resolveNodeWithFilter(ctx, req.Source, filter)
	if errors.Is(err, toolscontract.ErrNodeNotFound) {
		return toolscontract.CallPathResult{Gaps: []toolscontract.Gap{{Code: "source_not_found", From: req.Source, BreakpointNodeID: req.Source, TargetNodeID: req.Target}}}, nil
	}
	if err != nil {
		return toolscontract.CallPathResult{}, err
	}
	target, err := s.resolveNodeWithFilter(ctx, req.Target, filter)
	if errors.Is(err, toolscontract.ErrNodeNotFound) {
		return toolscontract.CallPathResult{Gaps: []toolscontract.Gap{{Code: "target_not_found", To: req.Target, BreakpointNodeID: req.Target, TargetNodeID: req.Target}}}, nil
	}
	if err != nil {
		return toolscontract.CallPathResult{}, err
	}
	policy := querypolicy.Policy{Profile: basetypes.FlowCall, Budget: querypolicy.Budget{MaxDepth: req.MaxDepth, MaxPaths: req.Limit, MaxEdges: req.ScanBudget, MaxCandidates: req.MaxCandidateBranches}, AllowedKinds: req.EdgeKinds, IncludeRouteHandlers: true, IncludeMethodDispatch: true,
		IncludeDynamicCandidates:   req.IncludeDynamicCandidates,
		IncludePotentialCandidates: req.IncludePotentialCandidates,
		Confidence:                 toGraphQueryConfidence(req.Confidence), IncludeEvidenceEdges: req.IncludeEvidenceEdges,
	}
	tracer, err := s.newCallPathTracer(ctx)
	if err != nil {
		return toolscontract.CallPathResult{}, err
	}
	traced, err := tracer.Trace(ctx, source.ID, target.ID, policy)
	if err != nil {
		return toolscontract.CallPathResult{}, err
	}
	result := toolscontract.CallPathResult{
		ScannedNodes: traced.Stats.VisitedStates,
		ScannedEdges: traced.Stats.TraversedEdges,
		Truncated:    traced.Truncated,
		LowerBound:   traced.LowerBound,
	}
	if len(traced.Stats.TruncationReasons) > 0 {
		result.TruncationReason = traced.Stats.TruncationReasons[len(traced.Stats.TruncationReasons)-1]
		if result.TruncationReason == graphquery.TruncationMaxEdges {
			result.TruncationReason = truncationScanBudget
		}
	}
	for _, path := range traced.Paths {
		matched, pathErr := nodeIDsMatchScope(ctx, s.store, path.Nodes, filter)
		if pathErr != nil {
			return toolscontract.CallPathResult{}, pathErr
		}
		if !matched {
			continue
		}
		converted := toolscontract.GraphPath{NodeIDs: append([]string(nil), path.Nodes...), Confidence: path.Confidence, State: string(path.State), LowerBound: traced.LowerBound}
		for _, edge := range path.Edges {
			converted.Edges = append(converted.Edges, edgeInfo(edge))
			converted.Explanations = append(converted.Explanations, edgeDescription(edge.Kind))
		}
		result.Paths = append(result.Paths, converted)
	}
	for _, path := range traced.PotentialPaths {
		converted := toolscontract.PotentialPath{
			PrefixNodes: append([]string(nil), path.PrefixNodes...),
			Status:      path.Status, Confidence: path.Confidence, ResolverReason: path.ResolverReason,
			CandidateEvidence: append([]basetypes.CandidateEvidence(nil), path.CandidateEvidence...),
			BoundaryRef: toolscontract.EdgeRef{
				From: path.BoundaryRef.From, To: path.BoundaryRef.To, Kind: path.BoundaryRef.Kind,
				FilePath: path.BoundaryRef.FilePath, Line: path.BoundaryRef.Line,
				ArgCount: path.BoundaryRef.ArgCount, Alias: path.BoundaryRef.Alias,
			},
		}
		for _, edge := range path.PrefixEdges {
			converted.PrefixEdges = append(converted.PrefixEdges, edgeInfo(edge))
		}
		if path.BoundaryEdge != nil {
			boundary := edgeInfo(path.BoundaryEdge)
			converted.BoundaryEdge = &boundary
		}
		result.PotentialPaths = append(result.PotentialPaths, converted)
	}
	for _, gap := range traced.Gaps {
		result.Gaps = append(result.Gaps, callPathGapInfo(gap))
	}
	return result, nil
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
