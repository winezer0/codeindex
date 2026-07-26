package mcp

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var impactKinds = map[basetypes.EdgeKind]bool{
	basetypes.EdgeCalls:      true,
	basetypes.EdgeImports:    true,
	basetypes.EdgeReferences: true,
}

// RiskHotspots 返回函数和方法的可解释静态审计优先级。
//
// 入参：
//   - req：仓库范围和结果数量限制。
//
// 返回值：
//   - RiskHotspotsResult：按固定评分排序的热点，分数不代表漏洞结论。
//   - error：当前实现不产生运行时错误。
func (s *Service) RiskHotspots(req RiskHotspotsRequest) (RiskHotspotsResult, error) {
	nodes := hotspotNodes(s.store, req.RepoPrefix)
	fans := hotspotFans(s.store, nodes)
	ranks := hotspotPageRanks(s.store)
	reachable := entrypointReachability(s.store, nodes, 5000)
	hotspots := make([]RiskHotspot, 0, len(nodes))
	for _, node := range nodes {
		fan := fans[node.ID]
		sensitive := sensitiveCallCount(s.store, s.store.GetOutEdges(node.ID))
		entry := reachable[node.ID]
		rank := ranks[node.ID]
		hotspots = append(hotspots, makeHotspot(node, fan, sensitive, entry, rank))
	}
	sort.SliceStable(hotspots, func(i, j int) bool {
		if hotspots[i].Score != hotspots[j].Score {
			return hotspots[i].Score > hotspots[j].Score
		}
		return hotspots[i].Node.ID < hotspots[j].Node.ID
	})
	limit := clampLimit(req.Limit)
	if len(hotspots) > limit {
		hotspots = hotspots[:limit]
	}
	return RiskHotspotsResult{Hotspots: hotspots, Formula: "score = 2*fan_in + fan_out + 10*sensitive_api_hits + 5*entrypoint_reachable + 100*page_rank"}, nil
}

func entrypointReachability(store graph_store.Reader, nodes []*basetypes.Node, budget int) map[string]bool {
	reachable := make(map[string]bool)
	queue := make([]string, 0)
	for _, node := range nodes {
		if len(entrypointKinds(node)) > 0 || len(entrypointEvidence(store.GetInEdges(node.ID))) > 0 {
			reachable[node.ID] = true
			queue = append(queue, node.ID)
		}
	}
	for len(queue) > 0 && budget > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, edge := range store.GetOutEdges(id) {
			budget--
			if budget < 0 || edge == nil || edge.Kind != basetypes.EdgeCalls || reachable[edge.To] {
				continue
			}
			reachable[edge.To] = true
			queue = append(queue, edge.To)
		}
	}
	return reachable
}

func hotspotNodes(store graph_store.Reader, repo string) []*basetypes.Node {
	out := make([]*basetypes.Node, 0)
	for _, kind := range deadCodeNodeKinds {
		for node := range store.NodesByKind(kind) {
			if nodeAllowed(node, repo, nil) {
				out = append(out, node)
			}
		}
	}
	return out
}

func hotspotFans(store graph_store.Reader, nodes []*basetypes.Node) map[string]graph_store.NodeFanRow {
	ids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		ids = append(ids, node.ID)
	}
	out := make(map[string]graph_store.NodeFanRow, len(ids))
	if agg, ok := store.(graph_store.NodeFanAggregator); ok {
		for _, row := range agg.NodeFanCounts(ids, []basetypes.EdgeKind{basetypes.EdgeCalls}, []basetypes.EdgeKind{basetypes.EdgeCalls}) {
			out[row.NodeID] = row
		}
		return out
	}
	for _, node := range nodes {
		out[node.ID] = graph_store.NodeFanRow{NodeID: node.ID, FanIn: countEdges(store.GetInEdges(node.ID), basetypes.EdgeCalls), FanOut: countEdges(store.GetOutEdges(node.ID), basetypes.EdgeCalls)}
	}
	return out
}

func hotspotPageRanks(store graph_store.Reader) map[string]float64 {
	out := map[string]float64{}
	ranker, ok := store.(graph_store.PageRanker)
	if !ok {
		return out
	}
	hits, err := ranker.PageRank(graph_store.PageRankOpts{NodeKinds: deadCodeNodeKinds, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}})
	if err != nil {
		return out
	}
	for _, hit := range hits {
		out[hit.NodeID] = hit.Rank
	}
	return out
}

func makeHotspot(node *basetypes.Node, fan graph_store.NodeFanRow, sensitive int, entry bool, rank float64) RiskHotspot {
	score := float64(2*fan.FanIn+fan.FanOut+10*sensitive) + rank*100
	factors := []string{}
	if fan.FanIn > 0 {
		factors = append(factors, "fan_in")
	}
	if fan.FanOut > 0 {
		factors = append(factors, "fan_out")
	}
	if sensitive > 0 {
		factors = append(factors, "sensitive_api_hits")
	}
	if entry {
		score += 5
		factors = append(factors, "entrypoint_reachable")
	}
	if rank > 0 {
		factors = append(factors, "page_rank")
	}
	return RiskHotspot{Node: nodeInfo(node), Score: score, FanIn: fan.FanIn, FanOut: fan.FanOut, SensitiveAPIHits: sensitive, EntrypointReachable: entry, PageRank: rank, Factors: factors}
}

func countEdges(edges []*basetypes.Edge, kind basetypes.EdgeKind) int {
	count := 0
	for _, edge := range edges {
		if edge != nil && edge.Kind == kind {
			count++
		}
	}
	return count
}
func sensitiveCallCount(store graph_store.Reader, edges []*basetypes.Edge) int {
	count := 0
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && isSensitiveNode(store.GetNode(edge.To), sensitiveRules()) {
			count++
		}
	}
	return count
}

// DependencyImpact 沿调用、导入和引用边反向查找受影响符号。
//
// 入参：
//   - req：目标符号、深度、结果数和扫描边预算。
//
// 返回值：
//   - DependencyImpactResult：受影响节点、反向证据路径和截断状态。
//   - error：目标无法解析时返回错误。
func (s *Service) DependencyImpact(req DependencyImpactRequest) (DependencyImpactResult, error) {
	root, err := s.resolveNode(req.Target)
	if err != nil {
		return DependencyImpactResult{}, err
	}
	depth, limit, budget := clampDepth(req.MaxDepth), clampLimit(req.Limit), req.ScanBudget
	if budget <= 0 {
		budget = 500
	}
	type state struct {
		id    string
		path  GraphPath
		depth int
	}
	queue := []state{{id: root.ID, path: GraphPath{NodeIDs: []string{root.ID}}}}
	seen := map[string]bool{root.ID: true}
	result := DependencyImpactResult{Root: nodeInfo(root)}
	for len(queue) > 0 && len(result.Affected) < limit {
		current := queue[0]
		queue = queue[1:]
		if current.depth >= depth {
			continue
		}
		for _, edge := range s.store.GetInEdges(current.id) {
			result.ScannedEdges++
			if result.ScannedEdges > budget {
				result.Truncated = true
				result.TruncationReason = "scan_budget"
				return result, nil
			}
			if edge == nil || !impactKinds[edge.Kind] || seen[edge.From] {
				continue
			}
			seen[edge.From] = true
			node := s.store.GetNode(edge.From)
			if node == nil {
				continue
			}
			path := GraphPath{NodeIDs: append([]string{edge.From}, current.path.NodeIDs...), Edges: append([]EdgeInfo{edgeInfo(edge)}, current.path.Edges...)}
			result.Affected = append(result.Affected, nodeInfo(node))
			result.Paths = append(result.Paths, path)
			queue = append(queue, state{id: node.ID, path: path, depth: current.depth + 1})
			if len(result.Affected) >= limit {
				result.Truncated = len(queue) > 0
				if result.Truncated {
					result.TruncationReason = "limit"
				}
				break
			}
		}
	}
	return result, nil
}

// ExplainNodeEdges 解释指定节点的相邻图边及其来源证据。
//
// 入参：
//   - req：节点 ID 或查询文本，以及最大边数。
//
// 返回值：
//   - ExplainNodeEdgesResult：按边类型分组的说明和证据。
//   - error：节点无法解析时返回错误。
func (s *Service) ExplainNodeEdges(req ExplainNodeEdgesRequest) (ExplainNodeEdgesResult, error) {
	query := req.ID
	if query == "" {
		query = req.Query
	}
	node, err := s.resolveNode(query)
	if err != nil {
		return ExplainNodeEdgesResult{}, err
	}
	limit := req.MaxEdges
	if limit <= 0 {
		limit = defaultMaxEdges
	}
	groups := map[basetypes.EdgeKind][]EdgeInfo{}
	for _, edges := range [][]*basetypes.Edge{s.store.GetInEdges(node.ID), s.store.GetOutEdges(node.ID)} {
		for _, edge := range edges {
			if edge != nil && len(groups[edge.Kind]) < limit {
				groups[edge.Kind] = append(groups[edge.Kind], edgeInfo(edge))
			}
		}
	}
	kinds := make([]string, 0, len(groups))
	for kind := range groups {
		kinds = append(kinds, string(kind))
	}
	sort.Strings(kinds)
	result := ExplainNodeEdgesResult{Node: nodeInfo(node)}
	for _, kind := range kinds {
		edgeKind := basetypes.EdgeKind(kind)
		result.Edges = append(result.Edges, EdgeExplanation{Kind: edgeKind, Description: edgeDescription(edgeKind), Edges: groups[edgeKind]})
	}
	return result, nil
}

func edgeDescription(kind basetypes.EdgeKind) string {
	switch kind {
	case basetypes.EdgeCalls:
		return "caller invokes callee"
	case basetypes.EdgeImports:
		return "source imports dependency"
	case basetypes.EdgeReferences:
		return "source references target"
	case basetypes.EdgeFrameworkEntry:
		return "framework runtime invokes entry point"
	case basetypes.EdgeDefines:
		return "source defines target"
	default:
		return "graph relationship evidence"
	}
}
