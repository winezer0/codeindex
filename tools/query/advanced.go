package query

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
	reachable := entrypointReachability(s.store, nodes, 5000)
	hotspots := make([]RiskHotspot, 0, len(nodes))
	for _, node := range nodes {
		fan := fans[node.ID]
		entry := reachable[node.ID]
		hotspots = append(hotspots, makeHotspot(node, fan, entry))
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
	return RiskHotspotsResult{Hotspots: hotspots, Formula: "score = 2*fan_in + fan_out + 5*entrypoint_reachable"}, nil
}

func entrypointReachability(store graph_store.ContextReadPort, nodes []*basetypes.Node, budget int) map[string]bool {
	reachable := make(map[string]bool)
	queue := make([]string, 0)
	for _, node := range nodes {
		if len(entrypointKinds(node)) > 0 || len(entrypointEvidence(readInEdges(store, node.ID))) > 0 {
			reachable[node.ID] = true
			queue = append(queue, node.ID)
		}
	}
	for len(queue) > 0 && budget > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, edge := range readOutEdges(store, id) {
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

func hotspotNodes(store graph_store.ContextReadPort, repo string) []*basetypes.Node {
	out := make([]*basetypes.Node, 0)
	for _, kind := range deadCodeNodeKinds {
		for _, node := range readNodesByKind(store, kind) {
			if nodeAllowed(node, repo, "", nil) {
				out = append(out, node)
			}
		}
	}
	return out
}

func hotspotFans(store graph_store.ContextReadPort, nodes []*basetypes.Node) map[string]graph_store.NodeFanRow {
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
		out[node.ID] = graph_store.NodeFanRow{NodeID: node.ID, FanIn: countEdges(readInEdges(store, node.ID), basetypes.EdgeCalls), FanOut: countEdges(readOutEdges(store, node.ID), basetypes.EdgeCalls)}
	}
	return out
}

func makeHotspot(node *basetypes.Node, fan graph_store.NodeFanRow, entry bool) RiskHotspot {
	score := float64(2*fan.FanIn + fan.FanOut)
	factors := []string{}
	if fan.FanIn > 0 {
		factors = append(factors, "fan_in")
	}
	if fan.FanOut > 0 {
		factors = append(factors, "fan_out")
	}
	if entry {
		score += 5
		factors = append(factors, "entrypoint_reachable")
	}
	return RiskHotspot{Node: nodeInfo(node), Score: score, FanIn: fan.FanIn, FanOut: fan.FanOut, EntrypointReachable: entry, Factors: factors}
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
	result := DependencyImpactResult{Root: nodeInfo(root), ScannedNodes: 1}
	depthBound := false
	for len(queue) > 0 && len(result.Affected) < limit {
		current := queue[0]
		queue = queue[1:]
		if current.depth >= depth {
			scanImpactDepthBoundary(s, current.id, seen, &depthBound)
			continue
		}
		for _, edge := range readInEdges(s.store, current.id) {
			result.ScannedEdges++
			if result.ScannedEdges > budget {
				result.Truncated = true
				result.TruncationReason = truncationScanBudget
				return result, nil
			}
			if edge == nil || !impactKinds[edge.Kind] || seen[edge.From] {
				continue
			}
			seen[edge.From] = true
			result.ScannedNodes++
			node := readNode(s.store, edge.From)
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
					result.TruncationReason = truncationLimit
				}
				break
			}
		}
	}
	if depthBound && !result.Truncated {
		result.Truncated = true
		result.TruncationReason = truncationMaxDepth
	}
	return result, nil
}

// scanImpactDepthBoundary checks whether unvisited nodes exist beyond the depth boundary.
func scanImpactDepthBoundary(s *Service, id string, seen map[string]bool, depthBound *bool) {
	for _, edge := range readInEdges(s.store, id) {
		if edge == nil || !impactKinds[edge.Kind] {
			continue
		}
		if !seen[edge.From] {
			*depthBound = true
			return
		}
	}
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
	for _, edges := range [][]*basetypes.Edge{readInEdges(s.store, node.ID), readOutEdges(s.store, node.ID)} {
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

// edgeDescription returns a human-readable explanation for a given edge kind.
func edgeDescription(kind basetypes.EdgeKind) string {
	switch kind {
	case basetypes.EdgeCalls:
		return "caller invokes callee"
	case basetypes.EdgeImports:
		return "source imports dependency"
	case basetypes.EdgeReExports:
		return "source re-exports target module symbols"
	case basetypes.EdgeReferences:
		return "source references target symbol"
	case basetypes.EdgeFrameworkEntry:
		return "framework runtime invokes entry point"
	case basetypes.EdgeDefines:
		return "source defines target symbol"
	case basetypes.EdgeContains:
		return "source contains target child node"
	case basetypes.EdgeMemberOf:
		return "member belongs to host type"
	case basetypes.EdgeParamOf:
		return "parameter belongs to owning function or type"
	case basetypes.EdgeArgOf:
		return "call-site argument flows to callee parameter"
	case basetypes.EdgeReturnsTo:
		return "called function returns value to caller variable"
	case basetypes.EdgeValueFlow:
		return "value flows from producer to consumer within same scope"
	case basetypes.EdgeImplements:
		return "type implements interface or abstract type"
	case basetypes.EdgeExtends:
		return "subtype extends or inherits from base type"
	case basetypes.EdgeOverrides:
		return "method overrides parent or interface method"
	case basetypes.EdgeInstantiates:
		return "code instantiates target type"
	case basetypes.EdgeProvides:
		return "provider exposes service or resource"
	case basetypes.EdgeConsumes:
		return "consumer uses external service or resource"
	case basetypes.EdgeMatches:
		return "consumer contract matches provider contract"
	case basetypes.EdgeBridges:
		return "contract bridge links to contract node"
	case basetypes.EdgeAnnotated:
		return "symbol is annotated with decorator or annotation"
	case basetypes.EdgeTests:
		return "test function exercises target code"
	case basetypes.EdgeReads:
		return "source reads target variable or field"
	case basetypes.EdgeWrites:
		return "source writes target variable or field"
	case basetypes.EdgeThrows:
		return "function may throw or return error type"
	case basetypes.EdgeReturns:
		return "function returns target type"
	case basetypes.EdgeTypedAs:
		return "variable or parameter declared with target type"
	case basetypes.EdgeCaptures:
		return "closure captures external variable"
	case basetypes.EdgeSpawns:
		return "function spawns asynchronous task"
	case basetypes.EdgeSends:
		return "code sends to channel"
	case basetypes.EdgeRecvs:
		return "code receives from channel"
	case basetypes.EdgeQueries:
		return "code queries database table"
	case basetypes.EdgeReadsCol:
		return "code reads database column"
	case basetypes.EdgeWritesCol:
		return "code writes database column"
	case basetypes.EdgeReadsConfig:
		return "code reads configuration item"
	case basetypes.EdgeWritesConfig:
		return "code writes configuration item"
	case basetypes.EdgeReadsEnv:
		return "code reads environment variable"
	case basetypes.EdgeExecutesProcess:
		return "code executes external process"
	case basetypes.EdgeAccessesField:
		return "code accesses struct field or property"
	case basetypes.EdgeTogglesFlag:
		return "code toggles feature flag"
	case basetypes.EdgeEmits:
		return "code emits log, metric, or pub/sub event"
	case basetypes.EdgeListensOn:
		return "subscriber listens on event or topic"
	case basetypes.EdgeGeneratedBy:
		return "generated file derived from source definition"
	case basetypes.EdgeDependsOnModule:
		return "code depends on module"
	case basetypes.EdgePackageWorkspaceMember:
		return "workspace root manages child package"
	case basetypes.EdgeRouteDispatches:
		return "route contract dispatches to handler"
	case basetypes.EdgeProducesTopic:
		return "producer publishes to message topic"
	case basetypes.EdgeConsumesTopic:
		return "consumer subscribes to message topic"
	case basetypes.EdgeModelsTable:
		return "ORM model maps to database table"
	case basetypes.EdgeRendersChild:
		return "parent component renders child component"
	case basetypes.EdgeAliases:
		return "type alias points to base type"
	case basetypes.EdgeComposes:
		return "type embeds or composes another type"
	case basetypes.EdgeCrossRepoCalls:
		return "cross-repository function call"
	case basetypes.EdgeCrossRepoImplements:
		return "cross-repository interface implementation"
	case basetypes.EdgeCrossRepoExtends:
		return "cross-repository type inheritance"
	case basetypes.EdgeConfigures:
		return "workload references config resource"
	case basetypes.EdgeMounts:
		return "workload mounts volume resource"
	case basetypes.EdgeExposes:
		return "resource exposes network port"
	case basetypes.EdgeDependsOn:
		return "entity depends on another entity"
	case basetypes.EdgeUsesEnv:
		return "workload uses environment variable"
	case basetypes.EdgeOwns:
		return "team owns file or directory"
	case basetypes.EdgeAuthored:
		return "person last modified code node"
	case basetypes.EdgeCoveredBy:
		return "function covered by test case"
	case basetypes.EdgeLicensedAs:
		return "file declared under license"
	case basetypes.EdgeSimilarTo:
		return "functions have highly similar content"
	case basetypes.EdgeSemanticallyRelated:
		return "functions are semantically related by diffusion"
	case basetypes.EdgeCoChange:
		return "files frequently co-modified in history"
	default:
		return "graph relationship evidence"
	}
}
