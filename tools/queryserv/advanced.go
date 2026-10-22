package queryserv

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

var impactKinds = map[basetypes.EdgeKind]bool{
	basetypes.EdgeCalls:      true,
	basetypes.EdgeReferences: true,
}

// RiskHotspots ranks structural review priorities and excludes explicitly external
// symbols by default. Unknown classifications remain eligible; scores are not vulnerabilities.
func (s *Service) RiskHotspots(ctx context.Context, req toolscontract.RiskHotspotsRequest) (toolscontract.RiskHotspotsResult, error) {
	for _, kind := range strings.Split(req.NodeKind, ",") {
		kind = strings.TrimSpace(kind)
		if kind != "" && kind != string(basetypes.KindFunction) && kind != string(basetypes.KindMethod) {
			return toolscontract.RiskHotspotsResult{}, fmt.Errorf("%w: %q", toolscontract.ErrInvalidHotspotNodeKind, req.NodeKind)
		}
	}
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	scopeNodes, err := readScopedNodes(ctx, s.store, hotspotNodeKinds, filter)
	if err != nil {
		return toolscontract.RiskHotspotsResult{}, err
	}
	nodes := filterHotspotNodes(scopeNodes, req)
	fans, err := hotspotFans(ctx, s.store, nodes)
	if err != nil {
		return toolscontract.RiskHotspotsResult{}, err
	}
	const reachabilityBudget = 5000
	reachable, reachabilityTruncated, scannedEdges, err := s.entrypointReachability(ctx, scopeNodes, filter, reachabilityBudget)
	if err != nil {
		return toolscontract.RiskHotspotsResult{}, err
	}
	hotspots := make([]toolscontract.RiskHotspot, 0, len(nodes))
	for _, node := range nodes {
		if !req.IncludeExternal && basetypes.IsExternalNode(node) {
			continue
		}
		fan := fans[node.ID]
		entry := reachable[node.ID]
		if req.EntrypointOnly && !entry {
			continue
		}
		hotspots = append(hotspots, makeHotspot(node, fan, entry))
	}
	sort.SliceStable(hotspots, func(i, j int) bool {
		if hotspots[i].Score != hotspots[j].Score {
			return hotspots[i].Score > hotspots[j].Score
		}
		return hotspots[i].Node.ID < hotspots[j].Node.ID
	})
	page, pageSize := normalizeHotspotPage(req)
	total := len(hotspots)
	totalPages := max(1, (total+pageSize-1)/pageSize)
	start := 0
	if page > totalPages {
		start = total
	} else if page > 1 {
		start = (page - 1) * pageSize
	}
	end := min(start+pageSize, total)
	hasMore := end < total
	truncated := reachabilityTruncated
	truncationReason := ""
	if reachabilityTruncated {
		truncationReason = toolscontract.TruncationReasonScanBudget
	}
	if hasMore {
		truncated = true
		if truncationReason == "" {
			truncationReason = toolscontract.TruncationReasonLimit
		}
	}
	effectiveFilter := req
	effectiveFilter.Limit = pageSize
	effectiveFilter.Page = page
	effectiveFilter.PageSize = pageSize
	return toolscontract.RiskHotspotsResult{
		Hotspots:           hotspots[start:end],
		Formula:            "score = 2*fan_in + fan_out + 5*entrypoint_reachable",
		ScoreVersion:       "v1",
		GeneratedAt:        time.Now().UTC(),
		Filter:             effectiveFilter,
		Limit:              pageSize,
		Total:              total,
		Page:               page,
		PageSize:           pageSize,
		TotalPages:         totalPages,
		HasMore:            hasMore,
		TotalExact:         !reachabilityTruncated,
		ScannedEdges:       scannedEdges,
		ReachabilityBudget: reachabilityBudget,
		Truncated:          truncated,
		TruncationReason:   truncationReason,
	}, nil
}

func normalizeHotspotPage(req toolscontract.RiskHotspotsRequest) (int, int) {
	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = clampLimit(req.Limit)
	}
	return page, pageSize
}
func (s *Service) entrypointReachability(ctx context.Context, nodes []*basetypes.Node, filter toolscontract.ScopeFilter, budget int) (map[string]bool, bool, int, error) {
	reachable := make(map[string]bool)
	if len(nodes) == 0 {
		return reachable, false, 0, nil
	}
	queue := make([]string, 0)
	scannedEdges := 0
	entrypoints, _, entrypointTruncated, err := s.resolveCodeEntrypoints(ctx, toolscontract.FindEntrypointsRequest{
		WorkspaceID: filter.WorkspaceID,
		RepoPrefix:  filter.RepoPrefix,
		ProjectID:   filter.ProjectID,
		ScopeID:     filter.ScopeID,
		Package:     filter.Package,
		Language:    filter.Language,
		// The hotspot node set intentionally excludes closures, so its size is
		// not a safe upper bound for scanning route-handler facts.
		ScanBudget: defaultScanBudget,
	})
	if err != nil {
		return nil, false, scannedEdges, err
	}
	// A route Contract can be the root when its handler is a closure. Keep the
	// Contract and closure in the traversal state, while hotspot output remains
	// restricted to ordinary functions and methods.
	routeEntrypoints := make(map[string]struct{})
	for _, finding := range entrypoints {
		if finding.Node.ID == "" {
			continue
		}
		if finding.Node.Kind == basetypes.KindContract || finding.Node.Kind == basetypes.KindEvent {
			routeEntrypoints[finding.Node.ID] = struct{}{}
		}
		if !reachable[finding.Node.ID] {
			reachable[finding.Node.ID] = true
			queue = append(queue, finding.Node.ID)
		}
	}
	if budget < 0 {
		budget = 0
	}
	truncated := false
	for len(queue) > 0 {
		if budget == 0 {
			truncated = true
			break
		}
		batchSize := min(len(queue), 64)
		batch := append([]string(nil), queue[:batchSize]...)
		queue = queue[batchSize:]
		outEdges, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, s.store, batch)
		if err != nil {
			return nil, false, scannedEdges, err
		}
		routeIDs := make([]string, 0, len(batch))
		for _, id := range batch {
			if _, ok := routeEntrypoints[id]; ok {
				routeIDs = append(routeIDs, id)
			}
		}
		inEdges := make(map[string][]*basetypes.Edge)
		if len(routeIDs) > 0 {
			inEdges, err = graph_store.ReadInEdgesByNodeIDsStrict(ctx, s.store, routeIDs)
			if err != nil {
				return nil, false, scannedEdges, err
			}
		}
		candidateIDs := make([]string, 0)
		candidateSeen := make(map[string]struct{})
		for _, id := range batch {
			for _, edge := range inEdges[id] {
				if budget == 0 {
					truncated = true
					break
				}
				budget--
				scannedEdges++
				if edge == nil || edge.Kind != basetypes.EdgeProvides || edge.From == "" {
					continue
				}
				if _, seen := candidateSeen[edge.From]; seen {
					continue
				}
				candidateSeen[edge.From] = struct{}{}
				candidateIDs = append(candidateIDs, edge.From)
			}
			if truncated {
				break
			}
			for _, edge := range outEdges[id] {
				if budget == 0 {
					truncated = true
					break
				}
				budget--
				scannedEdges++
				if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.To == "" || reachable[edge.To] {
					continue
				}
				if _, seen := candidateSeen[edge.To]; seen {
					continue
				}
				candidateSeen[edge.To] = struct{}{}
				candidateIDs = append(candidateIDs, edge.To)
			}
			if truncated {
				break
			}
		}
		if len(candidateIDs) > 0 {
			nextNodes, err := s.store.GetNodesByIDsContext(ctx, candidateIDs)
			if err != nil {
				return nil, false, scannedEdges, err
			}
			for _, id := range candidateIDs {
				next := nextNodes[id]
				if !nodeMatchesScopeFilter(next, filter) || reachable[id] {
					continue
				}
				reachable[id] = true
				queue = append(queue, id)
			}
		}
		if truncated {
			break
		}
	}
	return reachable, entrypointTruncated || truncated || len(queue) > 0 && budget == 0, scannedEdges, nil
}
func filterHotspotNodes(nodes []*basetypes.Node, req toolscontract.RiskHotspotsRequest) []*basetypes.Node {
	filtered := nodes
	if req.NodeKind != "" {
		filtered = make([]*basetypes.Node, 0, len(nodes))
		wantedKinds := make(map[basetypes.NodeKind]struct{})
		for _, kind := range strings.Split(req.NodeKind, ",") {
			if kind = strings.TrimSpace(kind); kind != "" {
				wantedKinds[basetypes.NodeKind(kind)] = struct{}{}
			}
		}
		for _, node := range nodes {
			if node != nil {
				if _, ok := wantedKinds[node.Kind]; !ok {
					continue
				}
				filtered = append(filtered, node)
			}
		}
	}
	if strings.TrimSpace(req.File) == "" {
		return filtered
	}
	byFile := make([]*basetypes.Node, 0, len(filtered))
	for _, node := range filtered {
		if sameGraphPath(node.FilePath, req.File) {
			byFile = append(byFile, node)
		}
	}
	return byFile
}
func hotspotFans(ctx context.Context, store graph_store.ContextReader, nodes []*basetypes.Node) (map[string]graph_store.NodeFanRow, error) {
	ids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		ids = append(ids, node.ID)
	}
	out := make(map[string]graph_store.NodeFanRow, len(ids))
	if agg, ok := store.(graph_store.ContextNodeFanAggregator); ok {
		rows, err := agg.NodeFanCountsContext(ctx, ids, []basetypes.EdgeKind{basetypes.EdgeCalls}, []basetypes.EdgeKind{basetypes.EdgeCalls})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.NodeID] = row
		}
		return out, nil
	}
	for _, node := range nodes {
		inEdges, err := readInEdges(ctx, store, node.ID)
		if err != nil {
			return nil, err
		}
		outEdges, err := readOutEdges(ctx, store, node.ID)
		if err != nil {
			return nil, err
		}
		out[node.ID] = graph_store.NodeFanRow{NodeID: node.ID, FanIn: countEdges(inEdges, basetypes.EdgeCalls), FanOut: countEdges(outEdges, basetypes.EdgeCalls)}
	}
	return out, nil
}
func makeHotspot(node *basetypes.Node, fan graph_store.NodeFanRow, entry bool) toolscontract.RiskHotspot {
	inValue := float64(fan.FanIn)
	outValue := float64(fan.FanOut)
	entryValue := 0.0
	if entry {
		entryValue = 1
	}
	score := 2*inValue + outValue + 5*entryValue
	factors := []string{}
	if fan.FanIn > 0 {
		factors = append(factors, "fan_in")
	}
	if fan.FanOut > 0 {
		factors = append(factors, "fan_out")
	}
	if entry {
		factors = append(factors, "entrypoint_reachable")
	}
	details := []toolscontract.HotspotFactorDetail{
		{Name: "fan_in", Value: inValue, Weight: 2, Contribution: 2 * inValue},
		{Name: "fan_out", Value: outValue, Weight: 1, Contribution: outValue},
		{Name: "entrypoint_reachable", Value: entryValue, Weight: 5, Contribution: 5 * entryValue},
	}
	return toolscontract.RiskHotspot{
		External: basetypes.IsExternalNode(node),
		Node:     nodeInfo(node), Score: score, FanIn: fan.FanIn, FanOut: fan.FanOut,
		EntrypointReachable: entry, Factors: factors, FactorDetails: details,
	}
}
func sameGraphPath(left, right string) bool {
	return filepath.ToSlash(strings.TrimSpace(left)) == filepath.ToSlash(strings.TrimSpace(right))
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
//   - toolscontract.DependencyImpactResult：受影响节点、反向证据路径和截断状态。
//   - error：目标无法解析时返回错误。
func (s *Service) DependencyImpact(ctx context.Context, req toolscontract.DependencyImpactRequest) (toolscontract.DependencyImpactResult, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	root, err := s.resolveNodeSearch(ctx, req.Target, filter)
	if err != nil {
		return toolscontract.DependencyImpactResult{}, err
	}
	depth, limit, budget := clampDepth(req.MaxDepth), clampLimit(req.Limit), req.ScanBudget
	if budget <= 0 {
		budget = 500
	}
	type state struct {
		id    string
		path  toolscontract.GraphPath
		depth int
	}
	queue := []state{{id: root.ID, path: toolscontract.GraphPath{NodeIDs: []string{root.ID}}}}
	seen := map[string]bool{root.ID: true}
	result := toolscontract.DependencyImpactResult{Root: nodeInfo(root), ScannedNodes: 1}
	depthBound := false
	for len(queue) > 0 && len(result.Affected) < limit {
		current := queue[0]
		queue = queue[1:]
		if current.depth >= depth {
			if err := scanImpactDepthBoundary(ctx, s, current.id, seen, filter, &depthBound); err != nil {
				return toolscontract.DependencyImpactResult{}, err
			}
			continue
		}
		edges, err := readInEdges(ctx, s.store, current.id)
		if err != nil {
			return toolscontract.DependencyImpactResult{}, err
		}
		for _, edge := range edges {
			if edge == nil || !impactKinds[edge.Kind] {
				continue
			}
			from, nodeErr := readNode(ctx, s.store, edge.From)
			if nodeErr != nil {
				return toolscontract.DependencyImpactResult{}, nodeErr
			}
			if !nodeMatchesScopeFilter(from, filter) {
				continue
			}
			result.ScannedEdges++
			if result.ScannedEdges > budget {
				result.Truncated = true
				result.TruncationReason = toolscontract.TruncationReasonScanBudget
				return result, nil
			}
			if edge == nil || !impactKinds[edge.Kind] || seen[edge.From] {
				continue
			}
			seen[edge.From] = true
			result.ScannedNodes++
			node, err := readNode(ctx, s.store, edge.From)
			if err != nil {
				return toolscontract.DependencyImpactResult{}, err
			}
			if node == nil {
				continue
			}
			path := toolscontract.GraphPath{NodeIDs: append([]string{edge.From}, current.path.NodeIDs...), Edges: append([]toolscontract.EdgeInfo{edgeInfo(edge)}, current.path.Edges...)}
			result.Affected = append(result.Affected, nodeInfo(node))
			result.Paths = append(result.Paths, path)
			queue = append(queue, state{id: node.ID, path: path, depth: current.depth + 1})
			if len(result.Affected) >= limit {
				result.Truncated = len(queue) > 0
				if result.Truncated {
					result.TruncationReason = toolscontract.TruncationReasonLimit
				}
				break
			}
		}
	}
	if depthBound && !result.Truncated {
		result.Truncated = true
		result.TruncationReason = toolscontract.TruncationReasonMaxDepth
	}
	return result, nil
}

// scanImpactDepthBoundary checks whether unvisited nodes exist beyond the depth boundary.
func scanImpactDepthBoundary(ctx context.Context, s *Service, id string, seen map[string]bool, filter toolscontract.ScopeFilter, depthBound *bool) error {
	edges, err := readInEdges(ctx, s.store, id)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil || !impactKinds[edge.Kind] {
			continue
		}
		node, err := readNode(ctx, s.store, edge.From)
		if err != nil {
			return err
		}
		if !nodeMatchesScopeFilter(node, filter) {
			continue
		}
		if !seen[edge.From] {
			*depthBound = true
			return nil
		}
	}
	return nil
}

// ExplainNodeEdges 解释指定节点的相邻图边及其来源证据。
//
// 入参：
//   - req：节点 ID 或查询文本，以及最大边数。
//
// 返回值：
//   - toolscontract.ExplainNodeEdgesResult：按边类型分组的说明和证据。
//   - error：节点无法解析时返回错误。
func (s *Service) ExplainNodeEdges(ctx context.Context, req toolscontract.ExplainNodeEdgesRequest) (toolscontract.ExplainNodeEdgesResult, error) {
	query := req.ID
	if query == "" {
		query = req.Query
	}
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	node, err := s.resolveNodeSearch(ctx, query, filter)
	if err != nil {
		return toolscontract.ExplainNodeEdgesResult{}, err
	}
	limit := req.MaxEdges
	if limit <= 0 {
		limit = defaultMaxEdges
	}
	groups := map[basetypes.EdgeKind][]toolscontract.EdgeInfo{}
	inEdges, err := readInEdges(ctx, s.store, node.ID)
	if err != nil {
		return toolscontract.ExplainNodeEdgesResult{}, err
	}
	outEdges, err := readOutEdges(ctx, s.store, node.ID)
	if err != nil {
		return toolscontract.ExplainNodeEdgesResult{}, err
	}
	inEdges, err = filterEdgesByScope(ctx, s.store, inEdges, filter)
	if err != nil {
		return toolscontract.ExplainNodeEdgesResult{}, err
	}
	outEdges, err = filterEdgesByScope(ctx, s.store, outEdges, filter)
	if err != nil {
		return toolscontract.ExplainNodeEdgesResult{}, err
	}
	for _, edges := range [][]*basetypes.Edge{inEdges, outEdges} {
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
	result := toolscontract.ExplainNodeEdgesResult{Node: nodeInfo(node)}
	for _, kind := range kinds {
		edgeKind := basetypes.EdgeKind(kind)
		result.Edges = append(result.Edges, toolscontract.EdgeExplanation{Kind: edgeKind, Description: edgeDescription(edgeKind), Edges: groups[edgeKind]})
	}
	return result, nil
}

// edgeDescription returns a human-readable explanation for a given edge kind.
func edgeDescription(kind basetypes.EdgeKind) string {
	switch kind {
	case basetypes.EdgeCalls:
		return "caller invokes callee"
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
	case basetypes.EdgeInstantiates:
		return "code instantiates target type"
	case basetypes.EdgeProvides:
		return "provider exposes service or resource"
	case basetypes.EdgeConsumes:
		return "consumer uses external service or resource"
	case basetypes.EdgeMatches:
		return "consumer contract matches provider contract"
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
	case basetypes.EdgeTypedAs, basetypes.EdgeTypeCandidate:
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
	case basetypes.EdgeRouteToHandler:
		return "route contract dispatches to handler"
	case basetypes.EdgeModelsTable:
		return "ORM model maps to database table"
	case basetypes.EdgeRendersChild:
		return "parent component renders child component"
	case basetypes.EdgeAliases:
		return "type alias points to base type"
	case basetypes.EdgeComposes:
		return "type embeds or composes another type"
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
	default:
		return "graph relationship evidence"
	}
}
