package mcp

import (
	"github.com/winezer0/codeindex/graph/graph_store"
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

// FindCallers 查询目标符号的调用者。
//
// 入参：
//   - req：目标符号、遍历深度和结果限制。
//
// 返回值：
//   - CallQueryResult：根节点、调用者节点和调用边。
//   - error：目标符号无法解析时返回错误。
func (s *Service) FindCallers(req CallQueryRequest) (CallQueryResult, error) {
	root, err := s.resolveNode(req.Symbol)
	if err != nil {
		return CallQueryResult{}, err
	}
	nodes, edges := s.walkCalls(root.ID, true, clampDepth(req.Depth), clampLimit(req.Limit))
	return CallQueryResult{Root: nodeInfo(root), Nodes: nodes, Edges: edges}, nil
}

// FindCallees 查询目标符号调用的下游符号。
//
// 入参：
//   - req：目标符号、遍历深度和结果限制。
//
// 返回值：
//   - CallQueryResult：根节点、被调用节点和调用边。
//   - error：目标符号无法解析时返回错误。
func (s *Service) FindCallees(req CallQueryRequest) (CallQueryResult, error) {
	root, err := s.resolveNode(req.Symbol)
	if err != nil {
		return CallQueryResult{}, err
	}
	nodes, edges := s.walkCalls(root.ID, false, clampDepth(req.Depth), clampLimit(req.Limit))
	return CallQueryResult{Root: nodeInfo(root), Nodes: nodes, Edges: edges}, nil
}

func (s *Service) walkCalls(rootID string, reverse bool, maxDepth, limit int) ([]NodeInfo, []EdgeInfo) {
	queue := []callStep{{id: rootID}}
	seen := map[string]bool{rootID: true}
	nodes := make([]NodeInfo, 0, limit)
	edges := make([]EdgeInfo, 0, limit)
	for len(queue) > 0 && len(nodes) < limit {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= maxDepth {
			continue
		}
		for _, e := range s.callEdges(cur.id, reverse) {
			nextID := e.To
			if reverse {
				nextID = e.From
			}
			if seen[nextID] {
				continue
			}
			seen[nextID] = true
			if n := s.store.GetNode(nextID); n != nil {
				nodes = append(nodes, nodeInfo(n))
				edges = append(edges, edgeInfo(e))
				queue = append(queue, callStep{id: nextID, depth: cur.depth + 1})
			}
			if len(nodes) >= limit {
				break
			}
		}
	}
	return nodes, edges
}

func (s *Service) callEdges(id string, reverse bool) []*basetypes.Edge {
	if reverse {
		return filterCallEdges(s.store.GetInEdges(id))
	}
	return filterCallEdges(s.store.GetOutEdges(id))
}

func filterCallEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, e := range edges {
		if e != nil && e.Kind == basetypes.EdgeCalls {
			out = append(out, e)
		}
	}
	return out
}

// TraceCallPath 查询两个符号之间的有界调用路径。
//
// 入参：
//   - req：起点、终点、最大深度和路径数量限制。
//
// 返回值：
//   - CallPathResult：调用路径集合。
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
	if reachable, ok := s.store.(graph_store.ReachableForwardByKinds); ok {
		visited := reachable.ReachableForwardByKinds([]string{source.ID}, []basetypes.EdgeKind{basetypes.EdgeCalls})
		if !visited[target.ID] {
			return CallPathResult{}, nil
		}
	}
	paths := s.findCallPaths(source.ID, target.ID, clampDepth(req.MaxDepth), clampLimit(req.Limit))
	return CallPathResult{Paths: paths}, nil
}

func (s *Service) findCallPaths(sourceID, targetID string, maxDepth, limit int) []GraphPath {
	if sourceID == targetID {
		return []GraphPath{{NodeIDs: []string{sourceID}}}
	}
	queue := []pathState{{id: sourceID, nodes: []string{sourceID}}}
	paths := make([]GraphPath, 0, limit)
	for len(queue) > 0 && len(paths) < limit {
		cur := queue[0]
		queue = queue[1:]
		if len(cur.edges) >= maxDepth {
			continue
		}
		for _, e := range s.callEdges(cur.id, false) {
			if containsID(cur.nodes, e.To) {
				continue
			}
			nextNodes := append(append([]string(nil), cur.nodes...), e.To)
			nextEdges := append(append([]EdgeInfo(nil), cur.edges...), edgeInfo(e))
			if e.To == targetID {
				paths = append(paths, GraphPath{NodeIDs: nextNodes, Edges: nextEdges})
				if len(paths) >= limit {
					break
				}
				continue
			}
			queue = append(queue, pathState{id: e.To, nodes: nextNodes, edges: nextEdges})
		}
	}
	return paths
}

func containsID(ids []string, id string) bool {
	for _, item := range ids {
		if item == id {
			return true
		}
	}
	return false
}
