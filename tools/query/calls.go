package query

import (
	"context"
	"errors"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/repoutils"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

type callStep struct {
	id    string
	depth int
}

func originsForMinTier(tier string) []string {
	switch tier {
	case basetypes.TierLSP:
		return []string{basetypes.OriginLSPResolved, basetypes.OriginLSPDispatch}
	case basetypes.TierAST:
		return []string{basetypes.OriginLSPResolved, basetypes.OriginLSPDispatch, basetypes.OriginASTResolved}
	case basetypes.TierHeuristic:
		return []string{basetypes.OriginLSPResolved, basetypes.OriginLSPDispatch, basetypes.OriginASTResolved, basetypes.OriginASTInferred, basetypes.OriginTextMatched, basetypes.OriginSpeculative}
	default:
		return nil
	}
}

type callSearch struct {
	service    *Service
	ctx        context.Context
	budget     queryBudget
	filter     toolscontract.ScopeFilter
	stats      queryStats
	seen       map[string]bool
	depthBound bool
	boundaries []toolscontract.PotentialSinkInfo
	err        error
}

// FindCallers 查询目标符号的调用者。
//
// 入参：
//   - req：目标符号、遍历深度、结果限制和扫描预算。
//
// 返回值：
//   - toolscontract.CallQueryResult：根节点、调用者节点、调用边和截断状态。
//   - error：目标符号无法解析时返回错误。
func (s *Service) FindCallers(ctx context.Context, req toolscontract.CallQueryRequest) (toolscontract.CallQueryResult, error) {
	return s.findCalls(ctx, req, true)
}

// FindCallees 查询目标符号调用的下游符号。
//
// 入参：
//   - req：目标符号、遍历深度、结果限制和扫描预算。
//
// 返回值：
//   - toolscontract.CallQueryResult：根节点、被调用节点、调用边和截断状态。
//   - error：目标符号无法解析时返回错误。
func (s *Service) FindCallees(ctx context.Context, req toolscontract.CallQueryRequest) (toolscontract.CallQueryResult, error) {
	return s.findCalls(ctx, req, false)
}

func (s *Service) findCalls(ctx context.Context, req toolscontract.CallQueryRequest, reverse bool) (toolscontract.CallQueryResult, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	root, err := s.resolveNodeWithFilter(ctx, req.Symbol, filter)
	if err != nil {
		return toolscontract.CallQueryResult{}, err
	}
	search := newCallSearch(ctx, s, normalizeBudget(req.Limit, req.Depth, req.ScanBudget), root.ID, filter)
	nodes, edges := search.walk(root.ID, reverse)
	if search.err != nil {
		return toolscontract.CallQueryResult{}, search.err
	}
	return toolscontract.CallQueryResult{
		Root: nodeInfo(root), Nodes: nodes, Edges: edges,
		Boundaries:   search.boundaries,
		ScannedNodes: search.stats.scannedNodes, ScannedEdges: search.stats.scannedEdges,
		Truncated: search.stats.truncated, TruncationReason: search.stats.truncationReason,
	}, nil
}

func newCallSearch(ctx context.Context, service *Service, budget queryBudget, rootID string, filter toolscontract.ScopeFilter) *callSearch {
	return &callSearch{
		service: service, ctx: ctx, budget: budget, filter: filter,
		seen:  map[string]bool{rootID: true},
		stats: queryStats{scannedNodes: 1},
	}
}

func (s *callSearch) walk(rootID string, reverse bool) ([]toolscontract.NodeInfo, []toolscontract.EdgeInfo) {
	queue := []callStep{{id: rootID}}
	nodes := make([]toolscontract.NodeInfo, 0, s.budget.limit)
	edges := make([]toolscontract.EdgeInfo, 0, s.budget.limit)
	for len(queue) > 0 && !s.stats.truncated {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= s.budget.maxDepth {
			s.scanDepthBoundary(cur.id, reverse)
			continue
		}
		for _, edge := range s.adjacent(cur.id, reverse) {
			if !s.scan(edge) {
				break
			}
			nextID, ok := nextCallNode(edge, reverse)
			if !ok || s.seen[nextID] {
				continue
			}
			if len(nodes) >= s.budget.limit {
				s.stats.truncate(truncationLimit)
				break
			}
			node, err := readNode(s.ctx, s.service.store, nextID)
			if err != nil {
				s.err = err
				break
			}
			if node == nil {
				if !reverse && repoutils.IsUnresolvedTarget(edge.To) {
					s.boundaries = append(s.boundaries, potentialSinkInfo(edge))
				}
				continue
			}
			if !nodeMatchesScopeFilter(node, s.filter) {
				s.seen[nextID] = true
				continue
			}
			s.seen[nextID] = true
			s.stats.scannedNodes++
			nodes = append(nodes, nodeInfo(node))
			edges = append(edges, edgeInfo(edge))
			queue = append(queue, callStep{id: nextID, depth: cur.depth + 1})
		}
	}
	s.finish()
	return nodes, edges
}

func (s *callSearch) scanDepthBoundary(id string, reverse bool) {
	for _, edge := range s.adjacent(id, reverse) {
		if !s.scan(edge) {
			return
		}
		nextID, ok := nextCallNode(edge, reverse)
		if ok && !s.seen[nextID] {
			node, err := readNode(s.ctx, s.service.store, nextID)
			if err != nil {
				s.err = err
				return
			}
			if !nodeMatchesScopeFilter(node, s.filter) {
				continue
			}
			s.depthBound = true
			return
		}
	}
}

func (s *callSearch) adjacent(id string, reverse bool) []*basetypes.Edge {
	var edges []*basetypes.Edge
	if reverse {
		var err error
		edges, err = readInEdges(s.ctx, s.service.store, id)
		if err != nil {
			s.err = err
		}
	} else {
		var err error
		edges, err = readOutEdges(s.ctx, s.service.store, id)
		if err != nil {
			s.err = err
		}
	}
	sort.SliceStable(edges, func(i, j int) bool { return callEdgeKey(edges[i]) < callEdgeKey(edges[j]) })
	return edges
}

func (s *callSearch) scan(edge *basetypes.Edge) bool {
	if s.stats.scannedEdges >= s.budget.scanBudget {
		s.stats.truncate(truncationScanBudget)
		return false
	}
	s.stats.scannedEdges++
	return true
}

func nextCallNode(edge *basetypes.Edge, reverse bool) (string, bool) {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return "", false
	}
	if reverse {
		return edge.From, true
	}
	return edge.To, true
}

func callEdgeKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind)
}

// TraceCallPath 查询两个符号之间的有界调用路径。
//
// 入参：
//   - req：起点、终点、最大深度、路径数量限制和扫描预算。
//
// 返回值：
//   - toolscontract.CallPathResult：调用路径、扫描量和截断状态。
//   - error：起点或终点无法解析时返回错误。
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
	policy := graphquery.CallPathPolicy{
		AllowedKinds: req.EdgeKinds, IncludeRoutes: req.IncludeRoutes, IncludeDispatch: callPathIncludeDispatch(req.IncludeDispatch),
		Confidence: toGraphQueryConfidence(req.Confidence), IncludeEvidenceEdges: req.IncludeEvidenceEdges,
		MaxDepth: req.MaxDepth, MaxPaths: req.Limit, ScanBudget: req.ScanBudget,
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

func toGraphQueryConfidence(filter toolscontract.ConfidenceFilter) graphquery.ConfidenceFilter {
	result := graphquery.ConfidenceFilter{MinConfidence: filter.MinConfidence, AllowedOrigins: append([]string(nil), filter.AllowedOrigins...)}
	for _, state := range filter.States {
		switch graphquery.ResolutionState(state) {
		case graphquery.StateConfirmed, graphquery.StatePotential, graphquery.StateUnresolved:
			result.States = append(result.States, graphquery.ResolutionState(state))
		}
	}
	return result
}

func callPathIncludeDispatch(value *bool) bool {
	if value == nil {
		return true
	}
	return *value
}

func callPathGapInfo(gap graphquery.CallPathGap) toolscontract.Gap {
	result := toolscontract.Gap{
		Code: gap.Code, From: gap.From, To: gap.To, BreakpointNodeID: gap.BreakpointNodeID,
		TargetNodeID: gap.TargetNodeID, Kind: gap.Kind, Origin: gap.Origin, Tier: gap.Tier,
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

func (s *callSearch) finish() {
	if s.depthBound {
		s.stats.truncate(truncationMaxDepth)
	}
}

func (s *callSearch) trackNode(id string) {
	if s.seen[id] {
		return
	}
	s.seen[id] = true
	s.stats.scannedNodes++
}
