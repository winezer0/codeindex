package query

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

type callStep struct {
	id    string
	depth int
}

type pathState struct {
	id    string
	nodes []string
	edges []EdgeInfo
}

type callSearch struct {
	service    *Service
	budget     queryBudget
	stats      queryStats
	seen       map[string]bool
	depthBound bool
}

// FindCallers 查询目标符号的调用者。
//
// 入参：
//   - req：目标符号、遍历深度、结果限制和扫描预算。
//
// 返回值：
//   - CallQueryResult：根节点、调用者节点、调用边和截断状态。
//   - error：目标符号无法解析时返回错误。
func (s *Service) FindCallers(req CallQueryRequest) (CallQueryResult, error) {
	return s.findCalls(req, true)
}

// FindCallees 查询目标符号调用的下游符号。
//
// 入参：
//   - req：目标符号、遍历深度、结果限制和扫描预算。
//
// 返回值：
//   - CallQueryResult：根节点、被调用节点、调用边和截断状态。
//   - error：目标符号无法解析时返回错误。
func (s *Service) FindCallees(req CallQueryRequest) (CallQueryResult, error) {
	return s.findCalls(req, false)
}

func (s *Service) findCalls(req CallQueryRequest, reverse bool) (CallQueryResult, error) {
	root, err := s.resolveNode(req.Symbol)
	if err != nil {
		return CallQueryResult{}, err
	}
	search := newCallSearch(s, normalizeBudget(req.Limit, req.Depth, req.ScanBudget), root.ID)
	nodes, edges := search.walk(root.ID, reverse)
	return CallQueryResult{
		Root: nodeInfo(root), Nodes: nodes, Edges: edges,
		ScannedNodes: search.stats.scannedNodes, ScannedEdges: search.stats.scannedEdges,
		Truncated: search.stats.truncated, TruncationReason: search.stats.truncationReason,
	}, nil
}

func newCallSearch(service *Service, budget queryBudget, rootID string) *callSearch {
	return &callSearch{
		service: service, budget: budget,
		seen:  map[string]bool{rootID: true},
		stats: queryStats{scannedNodes: 1},
	}
}

func (s *callSearch) walk(rootID string, reverse bool) ([]NodeInfo, []EdgeInfo) {
	queue := []callStep{{id: rootID}}
	nodes := make([]NodeInfo, 0, s.budget.limit)
	edges := make([]EdgeInfo, 0, s.budget.limit)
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
			node := s.service.store.GetNode(nextID)
			if node == nil {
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
			s.depthBound = true
			return
		}
	}
}

func (s *callSearch) adjacent(id string, reverse bool) []*basetypes.Edge {
	var edges []*basetypes.Edge
	if reverse {
		edges = append(edges, s.service.store.GetInEdges(id)...)
	} else {
		edges = append(edges, s.service.store.GetOutEdges(id)...)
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
//   - CallPathResult：调用路径、扫描量和截断状态。
//   - error：起点或终点无法解析时返回错误。
func (s *Service) TraceCallPath(req CallPathRequest) (CallPathResult, error) {
	source, err := s.resolveNode(req.Source)
	if err != nil {
		return CallPathResult{}, err
	}
	target, err := s.resolveNode(req.Target)
	if err != nil {
		return CallPathResult{}, err
	}
	search := newCallSearch(s, normalizeBudget(req.Limit, req.MaxDepth, req.ScanBudget), source.ID)
	paths := search.findPaths(source.ID, target.ID)
	return CallPathResult{
		Paths: paths, ScannedNodes: search.stats.scannedNodes, ScannedEdges: search.stats.scannedEdges,
		Truncated: search.stats.truncated, TruncationReason: search.stats.truncationReason,
	}, nil
}

func (s *callSearch) findPaths(sourceID, targetID string) []GraphPath {
	if sourceID == targetID {
		return []GraphPath{{NodeIDs: []string{sourceID}}}
	}
	queue := []pathState{{id: sourceID, nodes: []string{sourceID}}}
	paths := make([]GraphPath, 0, s.budget.limit)
	for len(queue) > 0 && !s.stats.truncated {
		cur := queue[0]
		queue = queue[1:]
		if len(cur.edges) >= s.budget.maxDepth {
			s.scanPathBoundary(cur)
			continue
		}
		for _, edge := range s.adjacent(cur.id, false) {
			if !s.scan(edge) {
				break
			}
			nextID, ok := nextCallNode(edge, false)
			if !ok || containsID(cur.nodes, nextID) {
				continue
			}
			s.trackNode(nextID)
			next := extendPath(cur, edge)
			if nextID != targetID {
				queue = append(queue, next)
				continue
			}
			if len(paths) >= s.budget.limit {
				s.stats.truncate(truncationLimit)
				break
			}
			paths = append(paths, graphPath(next.nodes, next.edges))
		}
	}
	s.finish()
	return paths
}

func graphPath(nodes []string, edges []EdgeInfo) GraphPath {
	explanations := make([]string, 0, len(edges))
	for _, edge := range edges {
		explanations = append(explanations, edgeDescription(edge.Kind))
	}
	return GraphPath{NodeIDs: nodes, Edges: edges, Explanations: explanations}
}

func (s *callSearch) scanPathBoundary(path pathState) {
	for _, edge := range s.adjacent(path.id, false) {
		if !s.scan(edge) {
			return
		}
		nextID, ok := nextCallNode(edge, false)
		if ok && !containsID(path.nodes, nextID) {
			s.depthBound = true
			return
		}
	}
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

func extendPath(path pathState, edge *basetypes.Edge) pathState {
	return pathState{
		id:    edge.To,
		nodes: append(append([]string(nil), path.nodes...), edge.To),
		edges: append(append([]EdgeInfo(nil), path.edges...), edgeInfo(edge)),
	}
}

func containsID(ids []string, id string) bool {
	for _, item := range ids {
		if item == id {
			return true
		}
	}
	return false
}
